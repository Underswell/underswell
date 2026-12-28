package sandbox

// ApprovedSandboxImageID is the Id of the sandbox image the owner approved BY NAME: the image f209430b (guard G
// in internal/guards holds the files it was built from) plus one layer built from
// images/sandbox/Dockerfile.angular at 4896f4ec, holding node, /node_modules and uw-vitest-observer. This Id
// only; any rebuild is a new digest and a new approval; the Angular guard (internal/guards) holds the layer's
// Dockerfile, its inputs and the driver's main package; the rest of the driver's product package is a recorded
// limit until M3.
const ApprovedSandboxImageID = "sha256:9abcb60582593321e34ef947af161fa31863f3f39f100c820002a99409ba6593"

// ApprovedSandboxImage is that image by its digest and no tag: the one value the server default, the e2e
// profiles, the e2e checks and the positive D1 row read. Docker resolves the reference by the Id (measured by the
// owner, record 2026-11-20-048).
const ApprovedSandboxImage = "uw-sandbox@" + ApprovedSandboxImageID
