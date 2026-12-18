package proxmox

import (
	"maps"
	"net/url"
	"strings"
	"testing"
)

func TestNewEfiDisk(t *testing.T) {
	base := QemuDevice{"storage": "vm-data", "format": "raw", "efitype": "4m", "pre-enrolled-keys": "0"}
	for _, source := range []string{"", "/run/vars.fd", "local:import/test+image.raw", "data:vm-100-disk-0"} {
		d := maps.Clone(base)
		size := "1"
		if source != "" {
			d["import-from"] = source
			size = "0"
		}
		if err := ValidateNewEfiDisk(d); err != nil {
			t.Fatal(err)
		}
		params := map[string]interface{}{}
		ConfigQemu{EFIDisk: d}.CreateQemuEfiParams(params)
		form, err := url.ParseQuery(string(ParamsToBody(params)))
		if err != nil {
			t.Fatal(err)
		}
		value := form.Get("efidisk0")
		if !strings.HasPrefix(value, "vm-data:"+size+",") || !strings.Contains(value, ",pre-enrolled-keys=0") || (source != "" && !strings.Contains(value, ",import-from="+source)) {
			t.Fatalf("unexpected encoding %q", value)
		}
	}
	for _, s := range []string{"", " ", "vars.fd", "relative:../vars.fd", "pool:/vars.fd", "pool:", "/run/../a", "pool:x,y=2", "/a%2cb", "/a\x00b", "/a\nb", "pool:import/../vars.fd", "pool:x=1", "/", "pool:."} {
		d := maps.Clone(base)
		d["import-from"] = s
		if ValidateNewEfiDisk(d) == nil {
			t.Errorf("accepted %q", s)
		}
	}
	for k, v := range map[string]string{"storage": "a,efitype=2m", "pre-enrolled-keys": "", "format": "qcow2", "efitype": "3m", "ms-cert": "2023k"} {
		d := maps.Clone(base)
		d["import-from"] = "iso:import/vars.raw"
		d[k] = v
		if ValidateNewEfiDisk(d) == nil {
			t.Errorf("accepted %s=%q", k, v)
		}
	}
	base["pre-enrolled-keys"] = "1"
	base["import-from"] = "data:import/vars.raw"
	for _, m := range []string{"2011", "2023", "2023w", "2023k", "20230", "other"} {
		d := maps.Clone(base)
		d["ms-cert"] = m
		if (ValidateNewEfiDisk(d) == nil) != (m != "other" && m != "20230") {
			t.Errorf("marker %q", m)
		}
		params := map[string]interface{}{}
		ConfigQemu{EFIDisk: d}.CreateQemuEfiParams(params)
		if !strings.Contains(params["efidisk0"].(string), ",ms-cert="+m) {
			t.Errorf("lost marker %q", m)
		}
	}
	if err := (ConfigQemu{EFIDisk: base}).Validate(&ConfigQemu{}, Version{}); err == nil || !strings.Contains(err.Error(), "only supported") {
		t.Errorf("update: %v", err)
	}
}

func TestEfiImportAndMarkerValidation(t *testing.T) {
	device := QemuDevice{"storage": "pool", "efitype": "2m", "pre-enrolled-keys": "1"}
	// Leave existing configurations with neither new option alone.
	if err := ValidateNewEfiDisk(device); err != nil {
		t.Fatal(err)
	}
	device["import-from"] = "/run/vars.fd"
	if err := ValidateNewEfiDisk(device); err == nil {
		t.Fatal("accepted pre-enrollment on a 2m import")
	}
	device["pre-enrolled-keys"] = "0"
	if err := ValidateNewEfiDisk(device); err != nil {
		t.Fatal(err)
	}
	delete(device, "import-from")
	device["efitype"], device["pre-enrolled-keys"], device["ms-cert"] = "4m", "1", "2023k"
	for _, format := range []string{"raw", "qcow2", "vmdk", "unknown", "raw,import-from=/run/vars.fd"} {
		device["format"] = format
		wantErr := format == "unknown" || strings.Contains(format, ",")
		if err := ValidateNewEfiDisk(device); (err != nil) != wantErr {
			t.Errorf("format %q: %v", format, err)
		}
	}
}
