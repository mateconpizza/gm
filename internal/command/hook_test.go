package command

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/mateconpizza/gm/internal/application"
	"github.com/mateconpizza/gm/internal/dbops"
	"github.com/mateconpizza/gm/internal/picker/menucfg"
	"github.com/mateconpizza/gm/internal/testutil"
	"github.com/mateconpizza/gm/internal/ui/formatter"
	"github.com/mateconpizza/gm/internal/ui/frame"
)

func TestHookInjectApp(t *testing.T) {
	t.Parallel()

	t.Run("injects config into empty context", func(t *testing.T) {
		t.Parallel()

		app := application.New()
		if err := app.Setup(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		app.Initialize()
		cmd := &cobra.Command{
			Use: "test",
		}

		// Ensure command has a context
		cmd.SetContext(t.Context())

		hook := HookInjectApp(app)

		err := hook(cmd, []string{})
		if err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}

		retrievedApp, err := application.FromContext(cmd.Context())
		if err != nil {
			t.Fatalf("expected config in context, got error: %v", err)
		}

		if retrievedApp != app {
			t.Errorf("expected same config instance, got different one")
		}
	})

	t.Run("handles nil context", func(t *testing.T) {
		t.Parallel()
		// Arrange
		app := application.New()
		if err := app.Setup(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		app.Initialize()

		cmd := &cobra.Command{
			Use: "test",
		}

		hook := HookInjectApp(app)

		err := hook(cmd, []string{})
		if err != nil {
			t.Fatalf("expected no error with nil context, got: %v", err)
		}

		retrievedApp, err := application.FromContext(cmd.Context())
		if err != nil {
			t.Fatalf("expected config in context, got error: %v", err)
		}

		if retrievedApp != app {
			t.Errorf("expected same config instance, got different one")
		}
	})

	t.Run("does not overwrite existing config in context", func(t *testing.T) {
		t.Parallel()

		originalApp := application.New()
		if err := originalApp.Setup(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		originalApp.DBName = "original"
		originalApp.Initialize()

		newApp := application.New()
		if err := newApp.Setup(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		newApp.DBName = "new"
		newApp.Initialize()

		cmd := &cobra.Command{
			Use: "test",
		}

		// Pre-inject original config
		ctx, err := application.ToContext(t.Context(), originalApp)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		cmd.SetContext(ctx)

		hook := HookInjectApp(newApp)
		err = hook(cmd, []string{})
		if err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}

		retrievedApp, err := application.FromContext(cmd.Context())
		if err != nil {
			t.Fatalf("expected config in context, got error: %v", err)
		}

		if retrievedApp.DBName != "original.db" {
			t.Errorf("expected original config to remain, got DBName=%s", retrievedApp.DBName)
		}

		if retrievedApp == newApp {
			t.Error("config was overwritten, expected original to remain")
		}
	})
}

func TestChainHooks(t *testing.T) {
	t.Parallel()
	t.Run("executes hooks in order", func(t *testing.T) {
		t.Parallel()

		var executed []string
		hook1 := func(cmd *cobra.Command, args []string) error {
			executed = append(executed, "hook1")
			return nil
		}

		hook2 := func(cmd *cobra.Command, args []string) error {
			executed = append(executed, "hook2")
			return nil
		}

		hook3 := func(cmd *cobra.Command, args []string) error {
			executed = append(executed, "hook3")
			return nil
		}

		chained := ChainHooks(hook1, hook2, hook3)
		cmd := &cobra.Command{Use: "test"}

		err := chained(cmd, []string{})
		if err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}

		if len(executed) != 3 {
			t.Fatalf("expected 3 hooks executed, got %d", len(executed))
		}

		if executed[0] != "hook1" || executed[1] != "hook2" || executed[2] != "hook3" {
			t.Errorf("hooks executed in wrong order: %v", executed)
		}
	})

	t.Run("stops on first error", func(t *testing.T) {
		t.Parallel()

		var executed []string
		testErr := errors.New("hook2 error")

		hook1 := func(cmd *cobra.Command, args []string) error {
			executed = append(executed, "hook1")
			return nil
		}

		hook2 := func(cmd *cobra.Command, args []string) error {
			executed = append(executed, "hook2")
			return testErr
		}

		hook3 := func(cmd *cobra.Command, args []string) error {
			executed = append(executed, "hook3")
			return nil
		}

		chained := ChainHooks(hook1, hook2, hook3)
		cmd := &cobra.Command{Use: "test"}

		err := chained(cmd, []string{})
		if !errors.Is(err, testErr) {
			t.Fatalf("expected testErr, got: %v", err)
		}

		if len(executed) != 2 {
			t.Fatalf("expected 2 hooks executed before error, got %d", len(executed))
		}

		if executed[0] != "hook1" || executed[1] != "hook2" {
			t.Errorf("unexpected execution order: %v", executed)
		}
	})

	t.Run("skips nil hooks", func(t *testing.T) {
		t.Parallel()
		var executed []string

		hook1 := func(cmd *cobra.Command, args []string) error {
			executed = append(executed, "hook1")
			return nil
		}

		hook2 := func(cmd *cobra.Command, args []string) error {
			executed = append(executed, "hook2")
			return nil
		}

		chained := ChainHooks(hook1, nil, hook2, nil)
		cmd := &cobra.Command{Use: "test"}

		err := chained(cmd, []string{})
		if err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}

		if len(executed) != 2 {
			t.Fatalf("expected 2 hooks executed (nils skipped), got %d", len(executed))
		}

		if executed[0] != "hook1" || executed[1] != "hook2" {
			t.Errorf("unexpected execution: %v", executed)
		}
	})

	t.Run("empty chain returns no error", func(t *testing.T) {
		t.Parallel()
		chained := ChainHooks()
		cmd := &cobra.Command{Use: "test"}

		err := chained(cmd, []string{})
		if err != nil {
			t.Fatalf("expected no error from empty chain, got: %v", err)
		}
	})
}

func TestHookGitSync(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		setupCmd func() *cobra.Command
		wantErr  error
	}{
		{
			name: "skip_git_sync_on_current_command",
			setupCmd: func() *cobra.Command {
				return &cobra.Command{
					Use:         "sync",
					Annotations: SkipGitSync,
				}
			},
			wantErr: nil,
		},
		{
			name: "skip_git_sync_on_parent_command",
			setupCmd: func() *cobra.Command {
				parent := &cobra.Command{
					Use:         "parent",
					Annotations: SkipGitSync,
					RunE: func(cmd *cobra.Command, args []string) error {
						return nil
					},
				}

				child := &cobra.Command{
					Use: "child",
					RunE: func(cmd *cobra.Command, args []string) error {
						return nil
					},
				}

				parent.AddCommand(child)

				return child
			},
			wantErr: nil,
		},
		{
			name: "context_canceled",
			setupCmd: func() *cobra.Command {
				return &cobra.Command{}
			},
			wantErr: context.Canceled,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cmd := tt.setupCmd()

			ctx := t.Context()
			if errors.Is(tt.wantErr, context.Canceled) {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			cmd.SetContext(ctx)

			if cmd == nil {
				defer func() {
					if r := recover(); r == nil {
						t.Fatalf("expected panic for nil command")
					}
				}()

				app := testutil.NewApp(t)

				_ = HookGitSync(app)(nil, nil)
				return
			}

			app := testutil.NewApp(t)
			err := HookGitSync(app)(cmd, nil)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("expected error %v, got %v", tt.wantErr, err)
				}

				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestHookFormatter(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string

		menuMode        bool
		outputFlagValue string
		outputFlagSet   bool
		initialMenuFmt  string
		skipOnCmd       bool
		skipOnParent    bool

		wantMenuFormat string
		wantErr        error
	}{
		{
			name:            "normal_menu_with_output_override",
			menuMode:        true,
			outputFlagValue: "oneline",
			outputFlagSet:   true,
			initialMenuFmt:  "brief",
			wantMenuFormat:  "oneline",
		},
		{
			name:            "output_flag_not_set_keeps_menu_format",
			menuMode:        true,
			outputFlagValue: "",
			outputFlagSet:   false,
			initialMenuFmt:  "brief",
			wantMenuFormat:  "brief",
		},
		{
			name:            "menu_mode_false_ignores_output_flag",
			menuMode:        false,
			outputFlagValue: "oneline",
			outputFlagSet:   true,
			initialMenuFmt:  "brief",
			wantMenuFormat:  "brief",
		},
		{
			name:           "empty_initial_menu_format_errors",
			menuMode:       false,
			outputFlagSet:  false,
			initialMenuFmt: "",
			wantMenuFormat: "",
		},
		{
			name:            "invalid_output_format_errors",
			menuMode:        true,
			outputFlagValue: "not-a-real-format",
			outputFlagSet:   true,
			initialMenuFmt:  "brief",
			wantMenuFormat:  "not-a-real-format",
			wantErr:         formatter.ErrUnknownFormatter,
		},
		{
			name:           "skip_annotation_on_command_itself",
			menuMode:       true,
			outputFlagSet:  true,
			initialMenuFmt: "brief",
			skipOnCmd:      true,
			wantMenuFormat: "brief",
		},
		{
			name:           "skip_annotation_on_parent_command",
			menuMode:       true,
			outputFlagSet:  true,
			initialMenuFmt: "brief",
			skipOnParent:   true,
			wantMenuFormat: "brief",
		},
		{
			name:            "boundary_single_char_format",
			menuMode:        true,
			outputFlagValue: "x",
			outputFlagSet:   true,
			initialMenuFmt:  "brief",
			wantMenuFormat:  "x",
			wantErr:         formatter.ErrUnknownFormatter,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			app := testutil.NewApp(t)
			app.Menu = &menucfg.Config{Format: tt.initialMenuFmt}
			app.Flags.Menu = tt.menuMode
			app.Flags.Output = tt.outputFlagValue

			parent := &cobra.Command{Use: "root"}
			cmd := &cobra.Command{Use: "sub"}
			parent.AddCommand(cmd)

			cmd.Flags().String("output", "", "output format")
			if tt.outputFlagSet {
				if err := cmd.Flags().Set("output", tt.outputFlagValue); err != nil {
					t.Fatalf("setup: failed to set output flag: %v", err)
				}
			}

			if tt.skipOnCmd {
				cmd.Annotations = SkipFormatter
			}
			if tt.skipOnParent {
				parent.Annotations = SkipFormatter
			}

			hook := HookFormatter(app)
			err := hook(cmd, nil)

			if tt.wantErr != nil {
				if err == nil {
					t.Fatalf("HookFormatter() expected error, got nil")
				}
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("HookFormatter() error = %v; want errors.Is match for %v", err, tt.wantErr)
				}
			} else if err != nil {
				t.Fatalf("HookFormatter() unexpected error: %v", err)
			}

			if app.Menu.Format != tt.wantMenuFormat {
				t.Fatalf("app.Menu.Format = %q; want %q", app.Menu.Format, tt.wantMenuFormat)
			}
		})
	}
}

func TestHookEnsureAppInitialize(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string

		cmdName     string
		unlockFlag  bool
		homeExists  bool
		mainDBExist bool

		wantErr error
	}{
		{
			name:       "dispatch_skips_init_command",
			cmdName:    "init",
			homeExists: false, // would otherwise error, but dispatch returns early
			wantErr:    nil,
		},
		{
			name:        "dispatch_skips_unlock_flag",
			cmdName:     "list",
			unlockFlag:  true,
			homeExists:  false, // would otherwise error, but dispatch returns early
			mainDBExist: false,
			wantErr:     nil,
		},
		{
			name:        "home_missing_not_initialized",
			cmdName:     "list",
			homeExists:  false,
			mainDBExist: false,
			wantErr:     application.ErrAppNoSetup,
		},
		{
			name:        "home_exists_main_db_missing",
			cmdName:     "list",
			homeExists:  true,
			mainDBExist: false,
			wantErr:     application.ErrMainNotFound,
		},
		{
			name:        "home_exists_main_db_exists_success",
			cmdName:     "list",
			homeExists:  true,
			mainDBExist: true,
			wantErr:     nil,
		},
		{
			name:        "unlock_flag_false_still_checks",
			cmdName:     "list",
			unlockFlag:  false,
			homeExists:  false,
			mainDBExist: false,
			wantErr:     application.ErrAppNoSetup,
		},
		{
			name:        "non_init_command_name_boundary",
			cmdName:     "initialize", // close to "init" but not an exact match
			homeExists:  false,
			mainDBExist: false,
			wantErr:     application.ErrAppNoSetup,
		},
		{
			name:        "home_and_db_both_exist_nested_path",
			cmdName:     "db",
			homeExists:  true,
			mainDBExist: true,
			wantErr:     nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			app := testutil.NewApp(t)

			dir := t.TempDir()
			dataDir := filepath.Join(dir, "data")

			if tt.homeExists {
				testutil.NewDir(t, dataDir)
			}

			if tt.mainDBExist {
				testutil.NewDir(t, dataDir)
				testutil.NewFile(t, dataDir, application.MainDBName, []byte{})
			}

			app.Path.Data = dataDir

			root := &cobra.Command{Use: app.Cmd}
			cmd := &cobra.Command{Use: tt.cmdName}
			root.AddCommand(cmd)

			cmd.Flags().Bool("unlock", false, "unlock")
			if tt.unlockFlag {
				if err := cmd.Flags().Set("unlock", "true"); err != nil {
					t.Fatalf("setup: failed to set unlock flag: %v", err)
				}
			}

			hook := HookEnsureAppInitialize(app)
			err := hook(cmd, nil)

			if tt.wantErr != nil {
				if err == nil {
					t.Fatalf("HookEnsureAppInitialize() expected error %v, got nil", tt.wantErr)
				}
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("HookEnsureAppInitialize() error = %v; want errors.Is match for %v", err, tt.wantErr)
				}
				return
			}

			if err != nil {
				t.Fatalf("HookEnsureAppInitialize() unexpected error: %v", err)
			}
		})
	}
}

func TestHookValidateRenameTarget(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		setup   func(app *application.App)
		wantErr error
	}{
		{
			name: "normal_valid_target",
			setup: func(app *application.App) {
				app.DBName = "user_data.db"
			},
			wantErr: nil,
		},
		{
			name: "main_database_exact_match",
			setup: func(app *application.App) {
				app.DBName = application.MainDBName
			},
			wantErr: dbops.ErrInvalidRename,
		},
		{
			name: "main_database_case_sensitive",
			setup: func(app *application.App) {
				// == comparison is case-sensitive, so this should not match the main DB
				app.DBName = strings.ToUpper(application.MainDBName)
			},
			wantErr: nil,
		},
		{
			name: "empty_dbname",
			setup: func(app *application.App) {
				app.DBName = ""
			},
			wantErr: nil,
		},
		{
			// Assuming DBBaseName() and DefaultDB() derive from DBName or match this naming convention.
			name: "default_database_exact_match",
			setup: func(app *application.App) {
				app.DBName = application.MainDBName
			},
			wantErr: dbops.ErrInvalidRename,
		},
		{
			name: "default_database_no_extension",
			setup: func(app *application.App) {
				// strip("main") == "main", matching strip("main.db")
				app.DBName = "main"
			},
			wantErr: dbops.ErrInvalidRename,
		},
		{
			name: "multiple_extensions_valid",
			setup: func(app *application.App) {
				app.DBName = "my_data.tar.gz"
			},
			wantErr: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			app := testutil.NewApp(t)
			tt.setup(app)

			root := &cobra.Command{Use: app.Cmd}
			cmd := &cobra.Command{Use: "rename"}
			cmd.SetContext(t.Context())
			root.AddCommand(cmd)

			hook := HookValidateRenameTarget(app)
			err := hook(cmd, []string{})

			if tt.wantErr != nil {
				if err == nil {
					t.Fatalf("ValidateRenameTarget() expected error %v, got nil", tt.wantErr)
				}
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("ValidateRenameTarget() expected error %v, got %v", tt.wantErr, err)
				}
				return
			}

			if err != nil {
				t.Fatalf("ValidateRenameTarget() unexpected error: %v", err)
			}
		})
	}
}

func TestHookFlagValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		flagType     string
		defaultValue string
		value        string
		changed      bool
		supported    []string
		wantErr      error
		wantErrMsg   string
	}{
		{
			name:         "unchanged_value",
			flagType:     "string",
			defaultValue: "invalid",
			supported:    []string{"json", "yaml"},
		},
		{
			name:      "valid_value",
			flagType:  "string",
			value:     "json",
			changed:   true,
			supported: []string{"json", "yaml"},
		},
		{
			name:      "invalid_value",
			flagType:  "string",
			value:     "xml",
			changed:   true,
			supported: []string{"json", "yaml"},
			wantErr:   ErrInvalidOption,
		},
		{
			name:      "empty_value_supported",
			flagType:  "string",
			value:     "",
			changed:   true,
			supported: []string{"", "json"},
		},
		{
			name:      "empty_value_unsupported",
			flagType:  "string",
			value:     "",
			changed:   true,
			supported: []string{"json", "yaml"},
			wantErr:   ErrInvalidOption,
		},
		{
			name:      "empty_supported_options",
			flagType:  "string",
			value:     "json",
			changed:   true,
			supported: nil,
			wantErr:   ErrInvalidOption,
		},
		{
			name:      "missing_flag",
			flagType:  "none",
			changed:   false,
			supported: []string{"json", "yaml"},
		},
		{
			name:       "wrong_flag_type",
			flagType:   "bool",
			value:      "true",
			changed:    true,
			supported:  []string{"true", "false"},
			wantErrMsg: "trying to get string value",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cmd := &cobra.Command{}

			switch tt.flagType {
			case "string":
				cmd.Flags().String("format", tt.defaultValue, "")
			case "bool":
				cmd.Flags().Bool("format", false, "")
			}

			if tt.changed {
				if err := cmd.Flags().Set("format", tt.value); err != nil {
					t.Fatalf("setting flag: %v", err)
				}
			}

			err := HookFlagValidation("format", tt.supported)(cmd, nil)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("HookFlagValidation() error = %v; want %v", err, tt.wantErr)
				}
				return
			}

			if tt.wantErrMsg != "" {
				if err == nil {
					t.Fatal("HookFlagValidation() expected error, got nil")
				}
				if !strings.Contains(err.Error(), tt.wantErrMsg) {
					t.Fatalf("HookFlagValidation() error = %q; want substring %q", err, tt.wantErrMsg)
				}
				return
			}

			if err != nil {
				t.Fatalf("HookFlagValidation() unexpected error: %v", err)
			}
		})
	}
}

func TestHookAppCfgVal(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name              string
		annotations       map[string]string
		parentAnnotations map[string]string
		mutate            func(*application.App)
		wantErr           error
	}{
		{
			name: "valid_config",
		},
		{
			name: "skip_validation_on_command",
			annotations: map[string]string{
				AnnotationSkipAppCfg: "true",
			},
			mutate: func(app *application.App) {
				app.UI.Border.Type = frame.Border("invalid")
			},
		},
		{
			name: "skip_validation_on_parent",
			parentAnnotations: map[string]string{
				AnnotationSkipAppCfg: "true",
			},
			mutate: func(app *application.App) {
				app.UI.Border.Type = frame.Border("invalid")
			},
		},
		{
			name: "annotation_false_does_not_skip",
			annotations: map[string]string{
				AnnotationSkipAppCfg: "false",
			},
			mutate: func(app *application.App) {
				app.UI.Border.Type = frame.Border("invalid")
			},
			wantErr: application.ErrInvalidConfig,
		},
		{
			name: "invalid_border",
			mutate: func(app *application.App) {
				app.UI.Border.Type = frame.Border("invalid")
			},
			wantErr: application.ErrInvalidConfig,
		},
		{
			name: "invalid_border_color",
			mutate: func(app *application.App) {
				app.UI.Border.Color = "42"
			},
			wantErr: application.ErrInvalidConfig,
		},
		{
			name: "invalid_glyphs",
			mutate: func(app *application.App) {
				app.UI.GlyphMode = formatter.GlyphMode("invalid")
			},
			wantErr: application.ErrInvalidConfig,
		},
		{
			name: "invalid_output_format",
			mutate: func(app *application.App) {
				app.UI.FormatMode = "invalid"
			},
			wantErr: application.ErrInvalidConfig,
		},
		{
			name: "invalid_menu_format",
			mutate: func(app *application.App) {
				app.Menu.Format = "invalid"
			},
			wantErr: application.ErrInvalidConfig,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			app := testutil.NewApp(t)
			if tt.mutate != nil {
				tt.mutate(app)
			}

			cmd := &cobra.Command{
				Use:         "view",
				Annotations: tt.annotations,
			}

			if tt.parentAnnotations != nil {
				parent := &cobra.Command{
					Use:         "config",
					Annotations: tt.parentAnnotations,
				}
				parent.AddCommand(cmd)
			}

			err := HookAppCfgVal(app)(cmd, nil)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("HookAppCfgVal() error = %v; want %v", err, tt.wantErr)
				}
				return
			}

			if err != nil {
				t.Fatalf("HookAppCfgVal() unexpected error: %v", err)
			}
		})
	}
}
