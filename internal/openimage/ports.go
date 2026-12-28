package openimage

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

// Published is one port of a running project that this machine reaches. Page is the last start's, the one the
// user opens. HTTP says that the part is asked by http: its ready check does, or it is the page.
type Published struct {
	Name, Address string // Address is localhost:NUMBER
	Port          int    // inside the container; a part of the project may look for it there
	Page, HTTP    bool
}

// Taken says that the port could not have its own number on this machine.
func (p Published) Taken() bool { return !strings.HasSuffix(p.Address, ":"+strconv.Itoa(p.Port)) }

// numbered publishes each port on 127.0.0.1 at its own number where that is free here, a page that calls its API at
// localhost:8080 finds it; else at the number that it had the last time (last), where that is free and no other
// port's own; else at a free one.
func numbered(ports []int, last map[int]int) (out []string) {
	for _, port := range ports {
		if free(port) {
			out = append(out, fmt.Sprintf("127.0.0.1:%d:%d", port, port))
		} else if was := last[port]; was != 0 && !slices.Contains(ports, was) && free(was) {
			out = append(out, fmt.Sprintf("127.0.0.1:%d:%d", was, port))
		} else {
			out = append(out, anyNumber([]int{port})...)
		}
	}
	return out
}

func anyNumber(ports []int) (out []string) {
	for _, port := range ports {
		out = append(out, fmt.Sprintf("127.0.0.1::%d", port))
	}
	return out
}

// numbers are the numbers on this machine of the ports that a running container publishes, none when there is no
// such container.
func (d Docker) numbers(ctx context.Context, container string) map[int]int {
	numbers := map[int]int{}
	out, _ := d.run(ctx, nil, "port", container)
	for _, line := range strings.Split(out, "\n") {
		inside, address, _ := strings.Cut(line, "/tcp -> ")
		port, err := strconv.Atoi(inside)
		if err != nil {
			continue
		}
		if was, err := strconv.Atoi(address[strings.LastIndex(address, ":")+1:]); err == nil {
			numbers[port] = was
		}
	}
	return numbers
}

// free: this user can listen there, and nothing else answers to "localhost" on that number.
func free(port int) bool {
	l, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		return false
	}
	l.Close()
	if l, err = net.Listen("tcp6", "[::1]:"+strconv.Itoa(port)); err != nil {
		return !errors.Is(err, syscall.EADDRINUSE)
	}
	l.Close()
	return true
}

// ports are the ports of every service and start, each once.
func (c Commands) ports() (out []int) {
	for _, s := range slices.Concat(c.Services, c.Starts) {
		if s.Port != 0 && !slices.Contains(out, s.Port) {
			out = append(out, s.Port)
		}
	}
	return out
}

// publishUp makes the port of every part that came up reachable: the page first, the last start that has a
// port, then the other starts and the services. services and starts are the outcomes in the file's order.
func (d Docker) publishUp(ctx context.Context, container string, c Commands, services, starts []Outcome) (out []Published, err error) {
	var all []Published
	add := func(s Step, o Outcome) {
		if o.Exit == 0 && s.Port != 0 {
			ready := strings.ToLower(s.Ready)
			all = append(all, Published{Name: o.Name, Port: s.Port,
				HTTP: strings.Contains(ready, "http") || strings.Contains(ready, "curl ") || strings.Contains(ready, "wget ")})
		}
	}
	for i := len(starts) - 1; i >= 0; i-- {
		add(c.Starts[i], starts[i])
	}
	if len(all) > 0 {
		all[0].Page, all[0].HTTP = true, true
	}
	for i, o := range services {
		add(c.Services[i], o)
	}
	for _, p := range all {
		if slices.ContainsFunc(out, func(o Published) bool { return o.Port == p.Port }) {
			continue
		}
		address, e := d.publish(ctx, container, c.Host, p.Port)
		if e != nil {
			err = e
			continue
		}
		p.Address = address
		out = append(out, p)
	}
	return out, err
}
