package proxmox

import (
	"errors"
	"path"
	"regexp"
	"strings"
)

var (
	efiStore = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]*$`)
	efiPath  = regexp.MustCompile(`^[A-Za-z0-9_./+-]+$`)
)

// ValidateNewEfiDisk checks create-only EFI options on the legacy QemuDevice API.
// A source is a storage volume ID or an absolute path on the node. It must
// represent a single property value before it is form encoded.
func ValidateNewEfiDisk(d QemuDevice) error {
	source, importing := d["import-from"]
	marker, marked := d["ms-cert"]
	if !importing && !marked {
		return nil
	}
	storage, _ := d["storage"].(string)
	if !efiStore.MatchString(storage) {
		return errors.New("invalid EFI destination storage")
	}
	if d["efitype"] != "4m" && d["efitype"] != "2m" {
		return errors.New("EFI type must be 2m or 4m")
	}
	if v := d["pre-enrolled-keys"]; v != "1" && v != "0" {
		return errors.New("EFI pre-enrolled-keys must be an explicit 0 or 1")
	}
	if d["efitype"] == "2m" && d["pre-enrolled-keys"] == "1" {
		return errors.New("pre-enrolled EFI keys require 4m")
	}
	if format, ok := d["format"]; ok {
		switch format {
		case "raw", "qcow2", "vmdk":
		default:
			return errors.New("unsupported EFI destination format")
		}
	}
	if marked {
		switch marker {
		case "2011", "2023", "2023w", "2023k":
		default:
			return errors.New("unsupported EFI ms-cert marker")
		}
		if d["efitype"] != "4m" || d["pre-enrolled-keys"] != "1" {
			return errors.New("an EFI ms-cert marker requires 4m and pre-enrolled-keys=1")
		}
	}
	if importing {
		s, _ := source.(string)
		if !path.IsAbs(s) {
			store, name, found := strings.Cut(s, ":")
			if !found || !efiStore.MatchString(store) || path.IsAbs(name) {
				return errors.New("EFI import-from requires a volume ID or absolute path")
			}
			s = name
		}
		if !efiPath.MatchString(s) || path.Clean(s) != s || s == "/" || s == "." || s == ".." || strings.HasPrefix(s, "../") {
			return errors.New("invalid EFI import-from path")
		}
		if f, ok := d["format"]; ok && f != "raw" {
			return errors.New("EFI import requires a raw destination")
		}
	}
	return nil
}
