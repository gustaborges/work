package staging

import (
	"fmt"
	"os"
	"path/filepath"
)

// Place moves everything in the stage under into, a slash-separated folder
// relative to the stage, so that Build plans it at that place in the Work. It
// runs after the Importer finishes, which therefore cannot tell where its files
// go. An empty into, or a stage nothing was written to, is left as it is.
//
// into must stay inside the stage; every other rule about destinations is
// Build's. After an error the stage is unusable.
func (s *Stage) Place(into string) error {
	if into == "" {
		return nil
	}
	dest := filepath.FromSlash(into)
	if !filepath.IsLocal(dest) || filepath.Clean(dest) == "." {
		return fmt.Errorf("staging: %q is not a folder inside the stage", into)
	}
	entries, err := os.ReadDir(s.Dir)
	if err != nil || len(entries) == 0 {
		return err
	}
	// The output is gathered aside first: it may itself hold entries along the
	// destination's path.
	aside, err := os.MkdirTemp(s.Dir, ".placing-*")
	if err != nil {
		return fmt.Errorf("staging: placing the output: %w", err)
	}
	for _, e := range entries {
		if err := os.Rename(filepath.Join(s.Dir, e.Name()), filepath.Join(aside, e.Name())); err != nil {
			return fmt.Errorf("staging: placing the output: %w", err)
		}
	}
	dest = filepath.Join(s.Dir, dest)
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return fmt.Errorf("staging: placing the output: %w", err)
	}
	if err := os.Chmod(aside, 0o755); err != nil {
		return fmt.Errorf("staging: placing the output: %w", err)
	}
	if err := os.Rename(aside, dest); err != nil {
		return fmt.Errorf("staging: placing the output: %w", err)
	}
	return nil
}
