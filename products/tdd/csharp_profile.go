package tdd

// CSharpPinVersion is the pin version of the C# observer, observer-csharp; Go's PinVersion is its own (6).
const CSharpPinVersion = 4 // 4: the UTF-8 character type; 3: one report per test assembly and target

// CSharp is the C# profile: the .NET SDK, xUnit and the offline NuGet feed in the approved C# image, observed by
// observer-csharp, with the C# control table.
func CSharp() Profile {
	return Profile{Language: "csharp", Command: "observer-csharp", DynamicCommand: "observer-csharp-pk", PinVersion: CSharpPinVersion, Decode: DecodeCSharpInput, Control: csharpControl, Image: "csharp"}
}
