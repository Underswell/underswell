package toolimage

// Net4xPath holds the targets file that skips the .NET Framework targets.
const Net4xPath = "/usr/local/share/uw/net4x.targets"

// Net4xHook is the MSBuild property whose file Microsoft.Common.targets imports after the project; unlike the ImportAfter
// directory it is not under the SDK's version, which composing does not know before it runs the image.
const Net4xHook = "CustomAfterMicrosoftCommonTargets"

// Net4xTargets switches the project's runner role off in the inner build of every .NET Framework target. Properties
// only: no task, no exec, no import.
const Net4xTargets = "<Project>" + nl +
	"  <PropertyGroup Condition=" + dq + "'$(TargetFrameworkIdentifier)' == '.NETFramework'" + dq + ">" + nl +
	"    <IsTestProject>false</IsTestProject>" + nl +
	"  </PropertyGroup>" + nl +
	"</Project>"

// net4xLines: a plain COPY of the context file (a layer, no RUN step) and an ENV (metadata only). No heredoc: the build runs
// on the legacy builder, which does not know that syntax.
func net4xLines() []string {
	return []string{"COPY " + Net4xFile + " " + Net4xPath, "ENV " + Net4xHook + "=" + Net4xPath}
}
