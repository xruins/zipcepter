package cmd

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestMapFlag(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    map[string]string
		wantErr bool
	}{
		{
			name: "single mapping",
			args: []string{"heic:jpg=convert - jpg:-"},
			want: map[string]string{"heic:jpg": "convert - jpg:-"},
		},
		{
			name: "multiple source extensions and command with = and commas",
			args: []string{"jpg,png:jxl=cjxl --brotli_effort=11 -x a,b - -"},
			want: map[string]string{"jpg,png:jxl": "cjxl --brotli_effort=11 -x a,b - -"},
		},
		{
			name: "mappings joined with commas",
			args: []string{"jpg,jpeg,JPG,JPEG,png,PNG:jxl=cjxl -q 100 -e 10 --brotli_effort=11 - -,wav:flac=flac -c -8 -"},
			want: map[string]string{
				"jpg,jpeg,JPG,JPEG,png,PNG:jxl": "cjxl -q 100 -e 10 --brotli_effort=11 - -",
				"wav:flac":                      "flac -c -8 -",
			},
		},
		{
			name: "repeated flag",
			args: []string{"jpg:jxl=cjxl - -", "wav:flac=flac -c -8 -"},
			want: map[string]string{"jpg:jxl": "cjxl - -", "wav:flac": "flac -c -8 -"},
		},
		{
			name:    "missing replacement extension",
			args:    []string{"jpg=cjxl - -"},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got map[string]string
			f := newMapFlag(&got)
			var err error
			for _, a := range tt.args {
				if err = f.Set(a); err != nil {
					break
				}
			}
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
