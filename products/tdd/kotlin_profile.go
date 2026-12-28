package tdd

import "underswell/internal/toolchain"

// KotlinPinVersion is the pin version of the Kotlin observer, observer-kotlin; Go has its own PinVersion.
const KotlinPinVersion = 4 // 4: the UTF-8 character type; 3: no text checks

// Kotlin is the Kotlin profile (Kotlin on Maven): the JDK, Maven, the Kotlin plugin and JUnit 5 in the approved Kotlin
// image, observed by observer-kotlin with the Kotlin control table, or for a Gradle build by observer-kotlin-gradle
// with the Gradle one, both with the image's runner roots.
func Kotlin() Profile {
	return Profile{Language: "kotlin", Command: "observer-kotlin", PinVersion: KotlinPinVersion, Decode: DecodeKotlinInput, Control: kotlinControl, Marker: toolchain.MavenMarker, Image: "kotlin",
		GradleCommand: "observer-kotlin-gradle", GradleDecode: DecodeKotlinGradleInput, GradleControl: gradleKotlinControl}
}
