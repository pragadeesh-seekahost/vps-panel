package agent

import "github.com/pragadeesh-seekahost/vps-panel/internal/platform"

// testOS is the profile agent tests run against: Ubuntu 24.04 as Detect
// returns it on a real server.
var testOS = func() *platform.Profile {
	p, err := platform.ForOS(platform.OS{ID: "ubuntu", VersionID: "24.04", Codename: "noble", PrettyName: "Ubuntu 24.04.1 LTS"})
	if err != nil {
		panic(err)
	}
	return p
}()
