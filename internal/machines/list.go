package machines

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"underswell/internal/openimage"
)

// readLimit is how long the daemon may take to name the projects.
const readLimit = 30 * time.Second

func (s *Service) projects(ctx context.Context) (map[string][]openimage.Image, error) {
	ctx, cancel := context.WithTimeout(ctx, readLimit)
	defer cancel()
	return s.Projects(ctx)
}

// List are the rows, this server first. No machine is contacted. Without the volume there is only this server, and
// the daemon is not asked.
func (s *Service) List(ctx context.Context) ([]View, error) {
	list, err := s.Store.List()
	if errors.Is(err, ErrNoVolume) {
		return []View{hereRow(nil)}, nil
	} else if err != nil {
		return nil, err
	}
	images, err := s.projects(ctx)
	if err != nil {
		return nil, err
	}
	rows := []View{hereRow(images)}
	for _, m := range list {
		rows = append(rows, Row(m, images))
	}
	return rows, nil
}

// Row is m, a row that was saved, as the page shows it. When the projects cannot be read the row has none and says so.
func (s *Service) Row(ctx context.Context, m Machine) View {
	images, err := s.projects(context.WithoutCancel(ctx))
	view := Row(m, images)
	if err != nil {
		view.ProjectsUnread = true
		s.Log.Error("machines: the projects of a row", "error", err.Error())
	}
	return view
}

// Remove deletes a machine that no project's image names. Every key volume stays: left are the projects without an
// image whose volume names the machine's address, unread says that a volume could not be read. With ErrBusy left are
// the projects that keep the machine.
func (s *Service) Remove(ctx context.Context, id string) (left []string, unread bool, err error) {
	m, err := s.find(id)
	if err != nil {
		return nil, false, err
	}
	// From the look at the images to the deletion no project is published for a machine.
	release, err := s.Hold(ctx)
	if err != nil {
		return nil, false, err
	}
	defer release()
	images, err := s.projects(ctx)
	if err != nil {
		return nil, false, err
	}
	busy := naming(images, id)
	if len(busy) > 0 {
		return busy, false, ErrBusy
	}
	// The volumes are listed before the record goes: when that fails, it stays.
	look, cancel := context.WithTimeout(ctx, readLimit)
	defer cancel()
	left, unread, err = s.KeyCopies(look, m.Address, images)
	if err != nil {
		return nil, false, err
	}
	if err := s.Store.Remove(ctx, id); err != nil {
		return nil, false, err
	}
	return left, unread, nil
}

// Copies are, after a new fingerprint of m, the key volumes as Remove names them; also a failed look is unread.
func (s *Service) Copies(ctx context.Context, m Machine) (left []string, unread bool) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), readLimit)
	defer cancel()
	images, err := s.projects(ctx)
	if err == nil {
		left, unread, err = s.KeyCopies(ctx, m.Address, images)
	}
	if err != nil {
		s.Log.Error("machines: the key copies", "error", err.Error())
		return nil, true
	}
	return left, unread
}

// NameOf is what Projects shows for an image's machine: the name by its id, else its address, "" for this server.
func (s *Service) NameOf(i openimage.Image) string {
	if i.Machine != "" {
		list, _ := s.Store.List()
		if at := slices.IndexFunc(list, func(m Machine) bool { return m.ID == i.Machine }); at >= 0 {
			return list[at].Name
		}
	}
	return strings.TrimSpace(i.On)
}
