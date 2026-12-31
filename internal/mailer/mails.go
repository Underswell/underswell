package mailer

import "context"

// The mails are plain text, short, in Spanish and English. A link is the address of the console that its owner
// configured, the page, and the key after #link=, which a browser sends to no server. It is in the mail and nowhere else.
const (
	enterPage = "/app/enter"

	inviteSubject = "Invitación a Underswell / Invitation to Underswell"
	confirmPage   = "/app/confirm"

	confirmSubject = "Confirme su correo en Underswell / Confirm your address in Underswell"
	movedSubject   = "Su correo en Underswell ha cambiado / Your address in Underswell changed"
	changedSubject = "Ha cambiado el correo de Underswell / How Underswell sends mail changed"
	forgotSubject  = "Contraseña de Underswell / Underswell password"
)

// Ready says whether mail is set up.
func (d *Desk) Ready(ctx context.Context) (bool, error) {
	set, err := d.store.MailSettings(ctx)
	return err == nil && set.Kind != "", err
}

func (d *Desk) link(page, key string) string { return d.console + page + "#link=" + key }

// SendInvitation queues the mail of an invitation and says whether it was taken; by is who invites.
func (d *Desk) SendInvitation(linkID, to, by, key string) bool {
	url := d.link(enterPage, key)
	return d.Submit(Job{LinkID: linkID, To: to, Subject: inviteSubject, Text: by + " le invita a usar Underswell.\n" +
		"Abra antes su acceso a la consola y entre por este enlace, que sirve una sola vez, durante 24 horas:\n\n" + url + "\n\n" +
		"---\n\n" + by + " invites you to use Underswell.\n" +
		"Open your way in to the console first, then this link. It works once, for 24 hours:\n\n" + url + "\n"})
}

// SendPassword queues the mail of "I forgot".
func (d *Desk) SendPassword(linkID, to, key string) {
	url := d.link(enterPage, key)
	d.Submit(Job{LinkID: linkID, To: to, Subject: forgotSubject, Text: "Alguien ha pedido una contraseña nueva para su cuenta de Underswell.\n" +
		"Abra antes su acceso a la consola y elíjala por este enlace, que sirve una sola vez, durante 1 hora:\n\n" + url + "\n\n" +
		"Si no ha sido usted, no haga nada: su contraseña sigue siendo la misma.\n\n" +
		"---\n\n" + "Somebody asked for a new password for your Underswell account.\n" +
		"Open your way in to the console first, then choose it by this link. It works once, for 1 hour:\n\n" + url + "\n\n" +
		"If it was not you, do nothing: your password stays as it is.\n"})
}

// SendConfirmation queues the mail that confirms an address; false when it ended at once as not sent.
func (d *Desk) SendConfirmation(linkID, to, key string) bool {
	url := d.link(confirmPage, key)
	return d.Submit(Job{LinkID: linkID, To: to, Subject: confirmSubject, Text: "Para confirmar que este correo es suyo en Underswell, abra antes su acceso a la consola y entre por este enlace,\n" +
		"que sirve una sola vez, durante 1 hora:\n\n" + url + "\n\n" +
		"Si no esperaba este mensaje, no haga nada.\n\n" +
		"---\n\n" + "To confirm that this address is yours in Underswell, open your way in to the console first, then this link.\n" +
		"It works once, for 1 hour:\n\n" + url + "\n\n" +
		"If you did not expect this message, do nothing.\n"})
}

// TellFormerAddress tells the confirmed address a person has left. It holds no link.
func (d *Desk) TellFormerAddress(to, username string) {
	taken := d.Submit(Job{To: to, Subject: movedSubject, Text: "La cuenta " + username + " de Underswell usa ahora otra dirección de correo, y esta ya no.\n" +
		"Si no ha sido usted, avise a otra persona de su instalación.\n\n" +
		"---\n\n" + "The account " + username + " of Underswell now uses another e-mail address, not this one.\n" +
		"If it was not you, tell another person of your installation.\n"})
	if !taken {
		d.lost(1)
	}
}

// TellMailChanged tells each address that by changed how mail is sent, with the sending as it was: whoever can change
// it can receive the recovery mail of others.
func (d *Desk) TellMailChanged(former *Former, to []string, by string) {
	refused := 0
	for _, address := range to {
		if !d.Submit(Job{To: address, With: former, Subject: changedSubject, Text: by + " ha cambiado cómo envía correo Underswell.\n" +
			"Si no lo esperaba, hable con esa persona.\n\n" +
			"---\n\n" + by + " changed how Underswell sends mail.\n" +
			"If you did not expect this, talk to that person.\n"}) {
			refused++
		}
	}
	d.lost(refused)
}
