// Package backupfile publishes completed backup stages without overwriting existing files.
package backupfile

import "os"

// Publish installs a stage in the same directory as destination.
// A hard link keeps publication atomic where supported. Otherwise reserve
// the filename exclusively before replacing the empty reservation.
func Publish(stage, destination string) error {
	if err := os.Link(stage, destination); err == nil {
		return nil
	}
	reservation, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if err := reservation.Close(); err != nil {
		os.Remove(destination)
		return err
	}
	if err := os.Rename(stage, destination); err != nil {
		os.Remove(destination)
		return err
	}
	return nil
}
