package product

// ForDynamic is the product an attempt runs when its dependencies were prepared (the dynamic sandbox): the variant p
// names, whose tool is the dynamic form of its observer, or p itself when it names none. The variant is a whole
// product, so its pin, its observation and its steps name its own tool.
func (p Product) ForDynamic() Product {
	if p.Dynamic == nil {
		return p
	}
	return *p.Dynamic
}

// DynEcosystem is the toolchain ecosystem a profile's products prepare their dependencies for in the dynamic sandbox, or ""
// for a profile that names none: the one place the engine and the verifier take it from.
func DynEcosystem(profile string) string {
	switch profile {
	case "java", "kotlin":
		return "jvm"
	case "csharp":
		return "dotnet"
	case "python":
		return "python"
	}
	return ""
}

// EcosystemOf is the ecosystem of the toolchain p is a product for, whatever a server runs: its profile's (rust and react too), or for a
// product with no profile the one it declares (Product.Ecosystem). It says what a product is and does not decide what a server
// runs: the engine's route does, and --dynamic-go gates go and rust. A product that declares none is "": an empty profile alone
// never means go.
func EcosystemOf(p Product) string {
	switch eco := DynEcosystem(p.ImageProfile); {
	case eco != "":
		return eco
	case p.ImageProfile == "rust":
		return "rust"
	case p.ImageProfile == "react":
		return "node"
	case p.ImageProfile == "":
		return p.Ecosystem
	}
	return ""
}
