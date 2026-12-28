package main

import "path/filepath"

const (
	runnerBinary = "/usr/local/libexec/uw-vessel"
	cltRoot      = "/Library/Developer/CommandLineTools"
)

// pinMeasured gathers group two (the measured projection).
func pinMeasured(c *pinCollector, tc, sdk string) {
	helper, err := c.h.helper()
	if err != nil {
		c.put("helper_sha256", "", err)
	} else {
		c.file("helper_sha256", helper)
	}
	c.file("runner_sha256", runnerBinary)
	c.vals["profile_sha256"] = confineProfileHash()
	c.sys("product_version", "kern.osproductversion")
	c.sys("product_build_version", "kern.osversion")
	c.sys("uname_release", "kern.osrelease")
	c.sys("uname_machine", "hw.machine")
	c.line("sip_status", "/usr/bin/csrutil", "status")
	c.line("swift_version", filepath.Join(tc, "usr/bin/swift"), "--version")
	for _, t := range [][2]string{{"swift_frontend_sha256", "swift-frontend"}, {"swift_package_sha256", "swift-package"},
		{"swift_driver_sha256", "swift-driver"}, {"clang_sha256", "clang"}} {
		c.file(t[0], filepath.Join(tc, "usr/bin", t[1]))
	}
	c.tree("testing_libraries_sha256", filepath.Join(tc, "usr/lib/swift/macosx/testing"))
	c.file("clt_ld_sha256", filepath.Join(cltRoot, "usr/bin/ld"))
	c.file("sdk_settings_sha256", filepath.Join(sdk, "SDKSettings.json"))
	c.tree("toolchain_manifest_sha256", tc)
	c.tree("sdk_manifest_sha256", sdk)
	c.tree("clt_bin_manifest_sha256", filepath.Join(cltRoot, "usr/bin"))
}
