package tdd

import "underswell/internal/toolchain"

// JavaPinVersion is the pin version of the Java observer, observer-java; Go has its own PinVersion.
const JavaPinVersion = 4 // 4: the UTF-8 character type; 3: no text checks

// Java is the Java profile: JDK, Maven or Gradle and JUnit 5 in the approved Java image, observed by observer-java with
// the Maven control table, or for a Gradle build by observer-java-gradle with the Gradle one, both with the image's
// runner roots.
func Java() Profile {
	return Profile{Language: "java", Command: "observer-java", PinVersion: JavaPinVersion, Decode: DecodeJavaInput, Control: mavenControl, Marker: toolchain.MavenMarker, Image: "java",
		GradleCommand: "observer-java-gradle", GradleDecode: DecodeJavaGradleInput, GradleControl: gradleControl}
}
