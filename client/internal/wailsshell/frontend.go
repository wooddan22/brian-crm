package wailsshell

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

var frontendSourceExtensions = map[string]bool{
	".css":  true,
	".html": true,
	".js":   true,
	".jsx":  true,
	".ts":   true,
	".tsx":  true,
}

var frontendRequiredControls = []string{
	"Cloud API URL",
	"Pairing code",
	"Connection",
	"Access",
	"Check Connection",
	"Check Access",
	"Manual Sync",
	"Start Background Sync",
	"Stop Background Sync",
	"Diagnostics",
	"Disconnect",
}

var frontendForbiddenTerms = []string{
	"dashboard",
	"deals",
	"customers",
	"cognito",
	"login",
	"web auth",
	"authentication",
	"oauth",
}

// InspectDesktopFrontend checks that the desktop frontend is separate from the
// web app and limited to the local sync utility surface.
func InspectDesktopFrontend(root string) (FrontendInspection, error) {
	if strings.TrimSpace(root) == "" {
		return FrontendInspection{}, fmt.Errorf("desktop frontend root is empty")
	}
	info, err := os.Stat(root)
	if err != nil {
		return FrontendInspection{}, fmt.Errorf("inspect desktop frontend root: %w", err)
	}
	if !info.IsDir() {
		return FrontendInspection{}, fmt.Errorf("desktop frontend root %q is not a directory", root)
	}

	inspection := FrontendInspection{}
	foundControls := map[string]bool{}
	compactSignals := map[string]bool{}

	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			relativeDir, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			if filepath.ToSlash(relativeDir) == "wailsjs/runtime" {
				return filepath.SkipDir
			}
			switch entry.Name() {
			case "node_modules", "dist", "build", ".vite", ".wails":
				return filepath.SkipDir
			default:
				return nil
			}
		}
		if !frontendSourceExtensions[strings.ToLower(filepath.Ext(path))] {
			return nil
		}

		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		inspection.SourceFiles = append(inspection.SourceFiles, relative)

		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(raw)
		lower := strings.ToLower(text)
		for _, control := range frontendRequiredControls {
			if strings.Contains(lower, strings.ToLower(control)) {
				foundControls[control] = true
			}
		}
		for _, term := range frontendForbiddenTerms {
			if strings.Contains(lower, term) {
				inspection.ForbiddenReferences = append(inspection.ForbiddenReferences, ForbiddenReference{
					Path:  relative,
					Value: term,
				})
			}
		}
		for _, importPath := range []string{"../frontend", "../../frontend", "../../../frontend", "client/frontend", "/frontend/src"} {
			if strings.Contains(lower, importPath) {
				inspection.ForbiddenReferences = append(inspection.ForbiddenReferences, ForbiddenReference{
					Path:  relative,
					Value: importPath,
				})
			}
		}
		for signal, token := range map[string]string{
			"utility": "utility-shell",
			"compact": "compact",
			"grid":    "grid",
		} {
			if strings.Contains(lower, token) {
				compactSignals[signal] = true
			}
		}
		return nil
	})
	if err != nil {
		return FrontendInspection{}, fmt.Errorf("walk desktop frontend: %w", err)
	}

	slices.Sort(inspection.SourceFiles)
	for _, control := range frontendRequiredControls {
		if foundControls[control] {
			inspection.RequiredControls = append(inspection.RequiredControls, control)
		}
	}
	inspection.CompactUtilityScope = len(inspection.RequiredControls) == len(frontendRequiredControls) &&
		compactSignals["utility"] &&
		compactSignals["compact"] &&
		compactSignals["grid"]

	return inspection, nil
}
