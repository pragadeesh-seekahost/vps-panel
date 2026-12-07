package agent

import "github.com/pragadeesh-seekahost/vps-panel/internal/platform"

var testOS = func() *platform.Profile {
	p, err := platform.ForOS(platform.OS{ID: "ubuntu", VersionID: "24.04", Codename: "noble", PrettyName: "Ubuntu 24.04.1 LTS"})
	if err != nil {
		panic(err)
	}
	return p
}()
