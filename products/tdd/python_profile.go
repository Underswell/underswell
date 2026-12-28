package tdd

// PythonPinVersion is the pin version of the Python observer, observer-python; Go has its own PinVersion.
const PythonPinVersion = 6 // 6: pytest loads the observer plugin; 5: the UTF-8 character type; 2: a writable copy that answers git; 3: pytest with its cache in
// /tmp/uw-pytest-cache, not -p no:cacheprovider; 4: src/ on the import path, plugins on

// Python is the Python profile: CPython and pytest from the approved Python image's library path, observed by
// observer-python, with the Python control table.
func Python() Profile {
	return Profile{Language: "python", Command: "observer-python", PinVersion: PythonPinVersion, Decode: DecodePythonInput, Control: pythonControl, Image: "python"}
}
