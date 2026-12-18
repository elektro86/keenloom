package exitreg

import (
	"sort"
	"sync"
)

// ExitDescriptor — контракт активного клиентского выхода (используется UI и будущим sing-box).
type ExitDescriptor struct {
	InstanceID  string `json:"instanceId"`
	Name        string `json:"name"`
	Engine      string `json:"engine"`
	Kind        string `json:"kind"`        // "tun"
	KernelIface string `json:"kernelIface"` // "opkgtun2"
	NDMSIface   string `json:"ndmsIface"`   // "OpkgTun2"
	LocalAddr   string `json:"localAddr"`   // "10.75.0.14/32"
	GatewayIP   string `json:"gatewayIp,omitempty"`
	RemoteHost  string `json:"remoteHost,omitempty"`
	MTU         int    `json:"mtu"`   // 1300
	State       string `json:"state"` // "up" | "connecting" | "degraded" | "down"
}

type Registry struct {
	mu       sync.RWMutex
	exits    map[string]ExitDescriptor
	onChange func(ExitDescriptor, bool)
	changes  map[string]chan struct{}
}

func NewRegistry(onChange func(ExitDescriptor, bool)) *Registry {
	return &Registry{
		changes: make(map[string]chan struct{}), exits: make(map[string]ExitDescriptor),
		onChange: onChange,
	}
}

func (r *Registry) Upsert(desc ExitDescriptor) {
	r.mu.Lock()
	if prev, ok := r.exits[desc.InstanceID]; !ok || prev != desc {
		if ok && prev.NDMSIface != desc.NDMSIface {
			r.notifyLocked(prev.NDMSIface)
		}
		r.notifyLocked(desc.NDMSIface)
	}
	r.exits[desc.InstanceID] = desc
	cb := r.onChange
	r.mu.Unlock()
	if cb != nil {
		cb(desc, false)
	}
}

func (r *Registry) Remove(instanceID string) {
	r.mu.Lock()
	prev, existed := r.exits[instanceID]
	delete(r.exits, instanceID)
	if existed {
		r.notifyLocked(prev.NDMSIface)
	}
	cb := r.onChange
	r.mu.Unlock()
	if existed && cb != nil {
		cb(prev, true)
	}
}

func (r *Registry) Get(instanceID string) (ExitDescriptor, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	d, ok := r.exits[instanceID]
	return d, ok
}

func (r *Registry) List() []ExitDescriptor {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]ExitDescriptor, 0, len(r.exits))
	for _, d := range r.exits {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].InstanceID < out[j].InstanceID })
	return out
}

// Expect records an interface before RAWCONF without exposing a usable exit.
func (r *Registry) Expect(iface string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if iface != "" && r.changes[iface] == nil {
		r.changes[iface] = make(chan struct{})
	}
}

func (r *Registry) notifyLocked(iface string) {
	if iface == "" {
		return
	}
	if ch := r.changes[iface]; ch != nil {
		close(ch)
	}
	r.changes[iface] = make(chan struct{})
}

// Watch returns a snapshot and a channel closed on the next change.
// A nil channel denotes an unmanaged interface.
func (r *Registry) Watch(iface string) (<-chan struct{}, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, ex := range r.exits {
		if ex.NDMSIface == iface {
			return r.changes[iface], ex.State == "up"
		}
	}
	return r.changes[iface], false
}
