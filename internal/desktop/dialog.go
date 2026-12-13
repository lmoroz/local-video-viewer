package desktop

import (
	"context"
	"log/slog"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// dialogCancelled is the message of the error Wails v3.1.0 returns on Windows
// when the user closes a file dialog without choosing anything. The error
// value lives in an internal Wails package, so it can only be told by text.
const dialogCancelled = "cancelled by user"

// DialogService is bound to the frontend. Every exported method becomes a
// frontend binding, so it has no others.
type DialogService struct{}

// PickFolder shows the native folder selection dialog over the calling window
// and returns the chosen folder, or "" when nothing was chosen. The dialog
// opens in startDir when that is an existing folder; an empty title means
// "Select the library folder".
func (DialogService) PickFolder(ctx context.Context, startDir, title string) string {
	if title == "" {
		title = "Select the library folder"
	}
	dialog := application.Get().Dialog.OpenFile().
		SetTitle(title).
		CanChooseDirectories(true).
		CanChooseFiles(false).
		SetDirectory(existingDir(startDir))
	if window, ok := ctx.Value(application.WindowKey).(application.Window); ok && window != nil {
		dialog.AttachToWindow(window)
	}

	path, err := dialog.PromptForSingleSelection()
	if err != nil {
		if err.Error() != dialogCancelled {
			slog.Warn("folder dialog failed", "err", err)
		}
		return ""
	}
	return path
}

// existingDir returns path if it is an existing folder and "" otherwise: the
// Windows dialog fails to open when its start folder does not exist.
func existingDir(path string) string {
	if path == "" {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return ""
	}
	return path
}
