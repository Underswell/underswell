package openimage

import "strings"

// The conversation of an open project is one text file in its image, talkFile. From the line FormMark on, every entry
// is in one form (users design v3, section 6): who speaks begins a line, "the user ana: ", and every further line of
// the entry is moved in by two spaces, so that nothing said, quoted or printed can look like a speaker. What stands
// before the first such line was written by an earlier release and is read as it was.

// The name beside an entry is what this file says, and a project of the open mode owns its container and can write the
// file: known limit, a name in a conversation is no proof. The record that counts is "who did what", in the database,
// which no project reaches. For the same reason an earlier release's text that quotes the line of the form and a
// speaker after it is read as that speaker.

// FormMark is the line at which the form begins.
const FormMark = "Underswell: conversation, form 2"

// The speakers of an entry; a user with a name has it after TheUser.
const (
	TheUser           = "the user"
	TheAgent          = "the agent"
	TheAgentAsks      = "the agent asks"
	UnderswellsRepeat = "Underswell's repeat"
	// UnderswellsNotice is what Underswell says beside the users' messages: it is no words of theirs.
	UnderswellsNotice = "Underswell's notice"
)

// TalkEntry is one entry of the conversation in its form, with its end of line: what who said. A text that begins with a
// line break stands whole under its speaker.
func TalkEntry(who, text string) string {
	text = strings.TrimRight(text, "\n")
	entry := who + ":"
	if text != "" && text[0] != '\n' {
		entry += " "
	}
	return entry + strings.ReplaceAll(text, "\n", "\n  ") + "\n"
}

// UserSaid is the entry of what a user said; by is who, "" when nobody is known.
func UserSaid(by, words string) string {
	if by != "" {
		by = " " + by
	}
	return TalkEntry(TheUser+by, words)
}

// marked is talk ready for one more entry: it ends with a line's end, also after an append that was cut short, and it
// has the line of the form.
func marked(talk string) string {
	if talk != "" && !strings.HasSuffix(talk, "\n") {
		talk += "\n"
	}
	if strings.Contains("\n"+talk, "\n"+FormMark+"\n") {
		return talk
	}
	return talk + FormMark + "\n"
}

// markScript does the same in the conversation's file, in a shell, before an entry is added to it. A command that
// cannot read the file fails it: neither the last byte nor the line of the form is guessed.
const markScript = "{ [ ! -s " + talkFile + " ] || { last=$(tail -c1 " + talkFile + ") && { [ -z \"$last\" ] || echo >>" + talkFile + "; }; }; } && " +
	"{ found=1; if [ -e " + talkFile + " ]; then found=0; grep -qxF '" + FormMark + "' " + talkFile + " || found=$?; fi; " +
	"case $found in 0) ;; 1) echo '" + FormMark + "' >>" + talkFile + " ;; *) false ;; esac; }"
