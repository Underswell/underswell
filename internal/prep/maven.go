package prep

import "path"

// probe is the stub class the Maven recipe writes into each module of the input copy (spike change 6): surefire then
// resolves its provider, and -D names only the stub, so no project code but the plugins runs while networked.
const probe = "UwPrepProbeTests"

// mavenSettings points Maven at the deps proxy; slice 2 adds the company mirrors and servers.
const mavenSettings = "<settings><proxies><proxy><id>uw-deps</id><active>true</active><protocol>https</protocol>" +
	"<host>proxy</host><port>3128</port></proxy></proxies></settings>" + nl

// The four skip words turn off the project's licence, format and style checks, which judge text and would fail on the
// files Underswell adds. The observers approved for Maven hold the same four. Maven is the Maven recipe: Maven's own
// lifecycle up to its unit phase, with the stub, into /out/m2. poms are the input pom.xml paths; each one's directory
// is a module.
func Maven(poms []string) Recipe {
	r := Recipe{Version: "maven-2", Env: []string{"HOME=/tmp", "JAVA_HOME=/opt/uw/jdk"}, Hosts: []string{"repo.maven.apache.org:443"},
		Argv: []string{"/opt/uw/maven/bin/mvn", "-B", "-ntp", "-s", "/tmp/uw/settings.xml", "-Duser.home=/tmp",
			"-Dmaven.repo.local=/out/m2", "-Dtest=" + probe, "-Dsurefire.failIfNoSpecifiedTests=false", "-Drat.skip=true", "-Dlicense.skip=true", "-Dspotless.check.skip=true",
			"-Dcheckstyle.skip=true", "test"},
		Files: []BundleFile{{"/tmp/uw/settings.xml", mavenSettings}}, Keep: []string{"m2"}, Dirs: []string{"m2"}}
	for _, p := range poms {
		if path.Base(p) == "pom.xml" {
			stub := path.Join(work, path.Dir(p), "src/test/java", probe+".java")
			r.Files = append(r.Files, BundleFile{stub, "public class " + probe + " {}" + nl})
		}
	}
	return r
}
