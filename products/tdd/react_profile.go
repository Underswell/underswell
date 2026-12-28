package tdd

// ReactPinVersion is the pin version of the React observer, observer-react; Go has its own PinVersion.
const ReactPinVersion = 4 // 4: the UTF-8 character type; 2: a writable copy that answers git; 3: Vitest with --update=none

// React is the React profile: Node, Vitest, TypeScript and Vite from the approved React image's /node_modules, observed
// by observer-react (the tests, then tsc and a Vite build), with the React control table.
func React() Profile {
	return Profile{Language: "react", Command: "observer-react", DynamicCommand: "observer-react-node", PinVersion: ReactPinVersion, Decode: DecodeReactInput, Control: reactControl, Image: "react"}
}
