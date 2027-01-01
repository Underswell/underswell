package installcli

// copilotWords are the sign-in's sentences in one language.
type copilotWords struct {
	Notice, HowTo, Plan, Paste, Keep, Other, NotToken, Question, Connected, Unchanged string
}

var copilotEnglish = copilotWords{
	Notice: "On personal plans GitHub may train on what you send, unless you switch it off: github.com, Settings, Copilot, Features.",
	HowTo: "You need a fine-grained token of your personal account. On GitHub open github.com/settings/personal-access-tokens/new. " +
		"Resource owner: your own account (with an organisation the permission is not there). " +
		"Then the tab Account, Add permissions, Copilot Requests. Nothing else.",
	Plan:      "A free plan works with the automatic choice only. A model by its name needs a paid plan.",
	Paste:     "Paste the token and press Enter (it is not shown).",
	Keep:      "Press Enter to keep the present one, or paste a new one (it is not shown).",
	Other:     "There is a token here from an earlier installation, of %s. Type use to use it, or paste a new one (it is not shown).",
	NotToken:  "that is not a fine-grained token",
	Question:  "One short question follows; it costs a small part of a credit.",
	Connected: "connected: copilot (answered by %s)",
	Unchanged: "nothing was changed",
}

var copilotSpanish = copilotWords{
	Notice: "En los planes personales GitHub puede entrenar con lo que usted env\xc3\xada, salvo que lo desactive: github.com, Settings, Copilot, Features.",
	HowTo: "Necesita un token fine-grained de su cuenta personal. En GitHub abra github.com/settings/personal-access-tokens/new. " +
		"Resource owner: su propia cuenta (con una organizaci\xc3\xb3n el permiso no aparece). " +
		"Luego la pesta\xc3\xb1a Account, Add permissions, Copilot Requests. Nada m\xc3\xa1s.",
	Plan:      "Un plan gratuito solo funciona con la elecci\xc3\xb3n autom\xc3\xa1tica. Un modelo por su nombre requiere un plan de pago.",
	Paste:     "Pegue el token y pulse Enter (no se muestra).",
	Keep:      "Pulse Enter para conservar el actual, o pegue uno nuevo (no se muestra).",
	Other:     "Aqu\xc3\xad hay un token de una instalaci\xc3\xb3n anterior, del %s. Escriba usar para usarlo, o pegue uno nuevo (no se muestra).",
	NotToken:  "eso no es un token fine-grained",
	Question:  "Sigue una pregunta corta; cuesta una peque\xc3\xb1a parte de un cr\xc3\xa9dito.",
	Connected: "conectado: copilot (respondi\xc3\xb3 %s)",
	Unchanged: "no se cambi\xc3\xb3 nada",
}
