package service

import (
	"golang.org/x/sys/windows/svc"
)

type handler struct{ run func(<-chan struct{}) error }

func (h handler) Execute(args []string, r <-chan svc.ChangeRequest, s chan<- svc.Status) (bool, uint32) {
	stop := make(chan struct{})
	done := make(chan error, 1)
	s <- svc.Status{State: svc.StartPending}
	go func() { done <- h.run(stop) }()
	s <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case e := <-done:
			if e != nil {
				return true, 1
			}
			return false, 0
		case c := <-r:
			switch c.Cmd {
			case svc.Interrogate:
				s <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				s <- svc.Status{State: svc.StopPending}
				close(stop)
				e := <-done
				if e != nil {
					return true, 1
				}
				return false, 0
			}
		}
	}
}
func Run(run func(<-chan struct{}) error) (bool, error) {
	yes, e := svc.IsWindowsService()
	if e != nil {
		return false, e
	}
	if !yes {
		return false, nil
	}
	return true, svc.Run("JetFXP-Server", handler{run})
}
