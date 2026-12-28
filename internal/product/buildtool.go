package product

// ForBuildTool is the product an attempt runs once its build tool is resolved: the variant p names in Gradle when the
// tool is exactly "gradle", else p itself. A product whose observer reads the reports Maven writes names the variant
// whose observer runs Gradle, so a Gradle build is observed by the command that builds it. The variant is a whole
// product, as in ForDynamic; the engine and the verifier take it from the dynamic form (ForDynamic first, then
// ForBuildTool), so a product that has both names its Gradle variant on its Dynamic one.
func (p Product) ForBuildTool(tool string) Product {
	if tool != "gradle" || p.Gradle == nil {
		return p
	}
	return *p.Gradle
}
