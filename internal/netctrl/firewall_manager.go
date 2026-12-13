package netctrl

import (
	"sort"
	"sync"
)

// FirewallManager координирует правила netfilter.d/85-keenloom.sh между независимыми модулями.
// Каждый модуль регистрирует свой набор правил под уникальным ownerID (например "vk-turn", "hub").
type FirewallManager struct {
	mu         sync.Mutex
	hookPath   string
	lockFile   string
	owners     map[string][]ServerFirewallRule
	hubOwners  map[string][]HubFirewallRule
	applyFn    func(hookPath, lockFile string, rules []ServerFirewallRule) error
	applyAllFn func(hookPath, lockFile string, rules []ServerFirewallRule, hubRules []HubFirewallRule) error
}

func NewFirewallManager(hookPath, lockFile string) *FirewallManager {
	if hookPath == "" {
		hookPath = DefaultNetfilterHook
	}
	if lockFile == "" {
		lockFile = DefaultNetfilterLock
	}
	return &FirewallManager{
		hookPath:   hookPath,
		lockFile:   lockFile,
		owners:     make(map[string][]ServerFirewallRule),
		hubOwners:  make(map[string][]HubFirewallRule),
		applyAllFn: ApplyNetfilterHookAll,
	}
}

// SetRules заменяет серверные правила указанного модуля и пересобирает общий netfilter-хук.
func (fm *FirewallManager) SetRules(ownerID string, rules []ServerFirewallRule) error {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	if len(rules) == 0 {
		delete(fm.owners, ownerID)
	} else {
		cp := make([]ServerFirewallRule, len(rules))
		copy(cp, rules)
		fm.owners[ownerID] = cp
	}
	return fm.applyLocked()
}

// SetHubRules заменяет правила Хаба указанного модуля и пересобирает общий netfilter-хук.
func (fm *FirewallManager) SetHubRules(ownerID string, rules []HubFirewallRule) error {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	if len(rules) == 0 {
		delete(fm.hubOwners, ownerID)
	} else {
		cp := make([]HubFirewallRule, len(rules))
		copy(cp, rules)
		fm.hubOwners[ownerID] = cp
	}
	return fm.applyLocked()
}

// ClearOwner удаляет все правила указанного модуля (вызывается при остановке/удалении компонента).
func (fm *FirewallManager) ClearOwner(ownerID string) error {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	delete(fm.owners, ownerID)
	delete(fm.hubOwners, ownerID)
	return fm.applyLocked()
}

// AllRules возвращает детерминированный список всех активных серверных правил всех модулей.
func (fm *FirewallManager) AllRules() []ServerFirewallRule {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	return fm.flattenLocked()
}

// AllHubRules возвращает детерминированный список всех активных правил Хаба.
func (fm *FirewallManager) AllHubRules() []HubFirewallRule {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	return fm.flattenHubLocked()
}

func (fm *FirewallManager) flattenLocked() []ServerFirewallRule {
	keys := make([]string, 0, len(fm.owners))
	for k := range fm.owners {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var all []ServerFirewallRule
	for _, k := range keys {
		all = append(all, fm.owners[k]...)
	}
	return all
}

func (fm *FirewallManager) flattenHubLocked() []HubFirewallRule {
	keys := make([]string, 0, len(fm.hubOwners))
	for k := range fm.hubOwners {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var all []HubFirewallRule
	for _, k := range keys {
		all = append(all, fm.hubOwners[k]...)
	}
	return all
}

func (fm *FirewallManager) applyLocked() error {
	if fm.applyFn != nil {
		return fm.applyFn(fm.hookPath, fm.lockFile, fm.flattenLocked())
	}
	if fm.applyAllFn == nil {
		return nil
	}
	return fm.applyAllFn(fm.hookPath, fm.lockFile, fm.flattenLocked(), fm.flattenHubLocked())
}
