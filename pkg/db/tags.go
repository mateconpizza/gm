package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"

	"github.com/mateconpizza/gm/pkg/bookmark"
)

// TagsCounter returns a map with tag as key and count as value.
func (r *SQLite) TagsCounter(ctx context.Context) (map[string]int, error) {
	q := `
		SELECT
      t.name,
      COUNT(bt.tag_id) AS tag_count
    FROM
      tags t
      LEFT JOIN bookmark_tags bt ON t.id = bt.tag_id
    GROUP BY
      t.id,
      t.name;`

	var results []struct {
		Name  string `db:"name"`
		Count int    `db:"tag_count"`
	}

	if err := r.DB.SelectContext(ctx, &results, q); err != nil {
		return nil, fmt.Errorf("error querying tags count: %w", err)
	}

	tagCounts := make(map[string]int, len(results))
	for _, row := range results {
		tagCounts[row.Name] = row.Count
	}

	return tagCounts, nil
}

// TagsList returns the list of tags.
func TagsList(ctx context.Context, r *SQLite) ([]string, error) {
	var tags []string
	err := r.DB.SelectContext(ctx, &tags, `SELECT name FROM tags ORDER BY name ASC`)
	if err != nil {
		return nil, fmt.Errorf("failed to get all tags: %w", err)
	}

	return tags, nil
}

// getOrCreateTag returns the tag ID.
func (r *SQLite) getOrCreateTag(ctx context.Context, tx *sqlx.Tx, s string) (int64, error) {
	if s == "" {
		// no tag to process
		return 0, nil
	}
	// try to get the tag within the transaction
	tagID, err := getTag(ctx, tx, s)
	if err != nil {
		return 0, fmt.Errorf("getting tag: error retrieving tag: %w", err)
	}
	// if the tag doesn't exist, create it within the transaction
	if tagID == 0 {
		tagID, err = createTag(ctx, tx, s)
		if err != nil {
			return 0, fmt.Errorf("creating tag: error creating tag: %w", err)
		}
		r.logger.Debug("tag created", "stage", "db-get-or-create-tag", "tag", s, "tag_id", tagID)
	}

	return tagID, nil
}

// associateTags associates tags to the given record.
func (r *SQLite) associateTags(ctx context.Context, tx *sqlx.Tx, b *bookmark.Bookmark) error {
	log := r.logger.With("stage", "db-associate-tags", "id", b.ID, "url", b.URL)
	log.Debug("associating tags", "tags", b.Tags)

	tags := strings.SplitSeq(b.Tags, ",")
	for tag := range tags {
		if tag == "" || tag == " " {
			continue
		}

		tagID, err := r.getOrCreateTag(ctx, tx, tag)
		if err != nil {
			return err
		}

		log.Debug("tag associated", "tag", tag, "tag_id", tagID)

		_ = tx.MustExecContext(
			ctx,
			"INSERT OR IGNORE INTO bookmark_tags (bookmark_id, tag_id) VALUES (?, ?)",
			b.ID,
			tagID,
		)
	}

	return nil
}

// cleanOrphanTagsTx removes all tags that are not associated with any
// bookmark.
func (r *SQLite) cleanOrphanTagsTx(ctx context.Context, tx *sqlx.Tx) error {
	res, err := tx.ExecContext(ctx, `
		DELETE FROM tags
		WHERE id NOT IN (
			SELECT DISTINCT tag_id FROM bookmark_tags
		);`)
	if err != nil {
		return err
	}

	if n, err := res.RowsAffected(); err == nil && n > 0 {
		r.logger.Debug("orphan tags removed", "stage", "db-clean-orphan-tags", "count", n)
	}

	return nil
}

// getTag returns the tag ID.
func getTag(ctx context.Context, tx *sqlx.Tx, tag string) (int64, error) {
	var tagID int64

	err := tx.QueryRowxContext(ctx, "SELECT id FROM tags WHERE name = ?", tag).Scan(&tagID)
	if errors.Is(err, sql.ErrNoRows) {
		// tag not found
		return 0, nil
	} else if err != nil {
		return 0, fmt.Errorf("getTag: error querying tag: %w", err)
	}

	return tagID, nil
}

// createTag creates a new tag.
func createTag(ctx context.Context, tx *sqlx.Tx, tag string) (int64, error) {
	result := tx.MustExecContext(
		ctx,
		"INSERT INTO tags (name) VALUES (?)",
		tag,
	)

	tagID, err := result.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("createTag: error getting last insert ID: %w", err)
	}

	return tagID, nil
}
