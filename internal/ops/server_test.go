package ops

import "testing"

func TestDockerAPTRepository(t *testing.T) {
	cases := []struct {
		name         string
		distro       Distro
		wantRepo     string
		wantCodename string
		wantErr      bool
	}{
		{"ubuntu server", Distro{ID: "ubuntu", VersionCodename: "noble", UbuntuCodename: "noble"}, "ubuntu", "noble", false},
		{"debian server", Distro{ID: "debian", VersionCodename: "bookworm"}, "debian", "bookworm", false},
		{"linux mint", Distro{ID: "linuxmint", IDLike: "ubuntu debian", VersionCodename: "zena", UbuntuCodename: "noble"}, "ubuntu", "noble", false},
		{"lmde", Distro{ID: "linuxmint", IDLike: "debian", VersionCodename: "faye", DebianCodename: "bookworm"}, "debian", "bookworm", false},
		{"pop os", Distro{ID: "pop", IDLike: "ubuntu debian", VersionCodename: "jammy", UbuntuCodename: "jammy"}, "ubuntu", "jammy", false},
		{"raspberry pi os", Distro{ID: "raspbian", IDLike: "debian", VersionCodename: "bookworm"}, "debian", "bookworm", false},
		{"debian derivative by version", Distro{ID: "kali", IDLike: "debian", VersionCodename: "kali-rolling", DebianVersion: "12.4"}, "debian", "bookworm", false},
		{"ubuntu derivative without codename", Distro{ID: "custom", IDLike: "ubuntu"}, "", "", true},
		{"not debian based", Distro{ID: "fedora"}, "", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo, codename, err := tc.distro.dockerAPTRepository()
			if tc.wantErr {
				if err == nil {
					t.Fatalf("esperava erro, obtive %s %s", repo, codename)
				}
				return
			}
			if err != nil {
				t.Fatalf("erro inesperado: %v", err)
			}
			if repo != tc.wantRepo || codename != tc.wantCodename {
				t.Fatalf("obtive %s/%s, esperava %s/%s", repo, codename, tc.wantRepo, tc.wantCodename)
			}
		})
	}
}
