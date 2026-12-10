//go:build darwin

package keychain

import (
	"sync"

	"github.com/ebitengine/purego/objc"
	"github.com/rm4n0s/glutter/internal/platform/darwin/cf"
	"github.com/rm4n0s/glutter/internal/platform/darwin/dl"
	"github.com/rm4n0s/glutter/internal/platform/darwin/objcx"
)

// New returns the secret store of this Mac or iPhone; platformName is "macos" or "ios". On macOS a program signed with an access
// group (the entitlement keychain-access-groups, or an application identifier, which a provisioning profile gives) keeps its items
// in the data-protection keychain, as an iOS app does; any other program (an ad hoc signature, `go run`) keeps them in the login
// keychain, where Keychain Access shows them under "login".
//
// flutter_secure_storage: flutter_secure_storage_darwin/darwin/flutter_secure_storage_darwin/Sources/flutter_secure_storage_darwin/FlutterSecureStorage.swift FlutterSecureStorage
func New(platformName string) *Store {
	return NewWithSystem(platformName, &realSystem{macOS: platformName == "macos"})
}

// security is the table of the Keychain Services functions and constants, bound once.
type security struct {
	itemCopyMatching func(query objc.ID, result *uintptr) int32
	itemAdd          func(attrs objc.ID, result *uintptr) int32
	itemUpdate       func(query, attrs objc.ID) int32
	itemDelete       func(query objc.ID) int32
	taskCreate       func(alloc uintptr) uintptr
	taskEntitlement  func(task uintptr, name objc.ID, errOut *uintptr) uintptr

	class, classGenericPassword, attrService, attrAccount, attrGeneric, attrLabel, valueData objc.ID
	returnData, returnAttributes, matchLimit, matchLimitAll, matchLimitOne                   objc.ID
	attrAccessible, accessibleAfterFirstUnlock, useDataProtectionKeychain                    objc.ID
}

var table = sync.OnceValue(func() *security {
	lib, err := dl.OpenFramework("Security")
	if err != nil {
		panic(err)
	}
	s := new(security)
	for _, b := range []struct {
		fptr   any
		symbol string
	}{
		{&s.itemCopyMatching, "SecItemCopyMatching"}, {&s.itemAdd, "SecItemAdd"}, {&s.itemUpdate, "SecItemUpdate"},
		{&s.itemDelete, "SecItemDelete"}, {&s.taskCreate, "SecTaskCreateFromSelf"},
		{&s.taskEntitlement, "SecTaskCopyValueForEntitlement"},
	} {
		if err := lib.Bind(b.fptr, b.symbol); err != nil {
			panic(err)
		}
	}
	// Data symbols: Symbol gives the address of the variable that holds the CFStringRef.
	for _, c := range []struct {
		dst    *objc.ID
		symbol string
	}{
		{&s.class, "kSecClass"}, {&s.classGenericPassword, "kSecClassGenericPassword"}, {&s.attrService, "kSecAttrService"},
		{&s.attrAccount, "kSecAttrAccount"}, {&s.attrGeneric, "kSecAttrGeneric"}, {&s.attrLabel, "kSecAttrLabel"},
		{&s.valueData, "kSecValueData"}, {&s.returnData, "kSecReturnData"}, {&s.returnAttributes, "kSecReturnAttributes"},
		{&s.matchLimit, "kSecMatchLimit"}, {&s.matchLimitAll, "kSecMatchLimitAll"}, {&s.matchLimitOne, "kSecMatchLimitOne"},
		{&s.attrAccessible, "kSecAttrAccessible"}, {&s.accessibleAfterFirstUnlock, "kSecAttrAccessibleAfterFirstUnlock"},
		{&s.useDataProtectionKeychain, "kSecUseDataProtectionKeychain"},
	} {
		addr, err := lib.Symbol(c.symbol)
		if err != nil {
			panic(err)
		}
		*c.dst = *(*objc.ID)(dl.Pointer(addr))
	}
	return s
})

// realSystem is System over Keychain Services, which may be called from any thread.
type realSystem struct {
	macOS bool
	once  sync.Once
	// dataProtection says whether a macOS program asks for the data-protection keychain.
	dataProtection bool
}

// useDataProtection says whether the program is signed with an access group (macOS only; iOS has only that keychain).
func (r *realSystem) useDataProtection() bool {
	r.once.Do(func() {
		if !r.macOS {
			return
		}
		s := table()
		task := s.taskCreate(0)
		if task == 0 {
			return
		}
		defer cf.Release(cf.Ref(task))
		objcx.WithPool(func() {
			for _, name := range []string{"keychain-access-groups", "com.apple.application-identifier"} {
				n := objcx.NewString(name)
				v := s.taskEntitlement(task, n, nil)
				objcx.Release(n)
				if v != 0 {
					cf.Release(cf.Ref(v))
					r.dataProtection = true
					return
				}
			}
		})
	})
	return r.dataProtection
}

// query makes the dictionary of a query (+1: release it), with the extra keys and values.
func (r *realSystem) query(q Item, extra ...objc.ID) objc.ID {
	s := table()
	keys := []objc.ID{s.class}
	values := []objc.ID{s.classGenericPassword}
	var owned []objc.ID
	add := func(key, value objc.ID, own bool) {
		keys = append(keys, key)
		values = append(values, value)
		if own {
			owned = append(owned, value)
		}
	}
	if q.Service != "" {
		add(s.attrService, objcx.NewString(q.Service), true)
	}
	if q.Account != "" {
		add(s.attrAccount, objcx.NewString(q.Account), true)
	}
	if q.Generic != "" {
		add(s.attrGeneric, objcx.NewData([]byte(q.Generic)), true)
	}
	if q.Label != "" {
		add(s.attrLabel, objcx.NewString(q.Label), true)
	}
	if r.useDataProtection() {
		add(s.useDataProtectionKeychain, objcx.NewNumberBool(true), true)
	}
	for i := 0; i+1 < len(extra); i += 2 {
		add(extra[i], extra[i+1], false)
	}
	d := objcx.NewDictionary(keys, values)
	for _, o := range owned {
		objcx.Release(o)
	}
	return d
}

// item reads the attributes of a result dictionary.
func item(attrs objc.ID) Item {
	s := table()
	get := func(key objc.ID) objc.ID { return attrs.Send(objcx.Sel("objectForKey:"), key) }
	it := Item{Service: objcx.String(get(s.attrService)), Account: objcx.String(get(s.attrAccount)),
		Label: objcx.String(get(s.attrLabel))}
	if g := get(s.attrGeneric); g != 0 {
		it.Generic = string(objcx.DataBytes(g))
	}
	return it
}

func (r *realSystem) Find(q Item) ([]Item, int32) {
	s := table()
	var out []Item
	var status int32
	objcx.WithPool(func() {
		yes := objcx.NewNumberBool(true)
		defer objcx.Release(yes)
		d := r.query(q, s.returnAttributes, yes, s.matchLimit, s.matchLimitAll)
		defer objcx.Release(d)
		var result uintptr
		status = s.itemCopyMatching(d, &result)
		if status != StatusSuccess || result == 0 {
			return
		}
		arr := objc.ID(result)
		defer objcx.Release(arr)
		for i := range objcx.ArrayCount(arr) {
			out = append(out, item(objcx.ArrayAt(arr, i)))
		}
	})
	return out, status
}

func (r *realSystem) Get(q Item) ([]byte, int32) {
	s := table()
	var secret []byte
	var status int32
	objcx.WithPool(func() {
		yes := objcx.NewNumberBool(true)
		defer objcx.Release(yes)
		d := r.query(q, s.returnData, yes, s.matchLimit, s.matchLimitOne)
		defer objcx.Release(d)
		var result uintptr
		status = s.itemCopyMatching(d, &result)
		if status != StatusSuccess || result == 0 {
			return
		}
		data := objc.ID(result)
		secret = objcx.DataBytes(data)
		objcx.Release(data)
		if secret == nil {
			secret = []byte{}
		}
	})
	return secret, status
}

func (r *realSystem) Add(it Item, secret []byte) int32 {
	s := table()
	var status int32
	objcx.WithPool(func() {
		data := objcx.NewData(secret)
		defer objcx.Release(data)
		d := r.query(it, s.valueData, data, s.attrAccessible, s.accessibleAfterFirstUnlock)
		defer objcx.Release(d)
		status = s.itemAdd(d, nil)
	})
	return status
}

func (r *realSystem) Update(q Item, label string, secret []byte) int32 {
	s := table()
	var status int32
	objcx.WithPool(func() {
		d := r.query(Item{Service: q.Service, Account: q.Account, Generic: q.Generic})
		defer objcx.Release(d)
		data := objcx.NewData(secret)
		defer objcx.Release(data)
		l := objcx.NewString(label)
		defer objcx.Release(l)
		changes := objcx.NewDictionary([]objc.ID{s.valueData, s.attrLabel}, []objc.ID{data, l})
		defer objcx.Release(changes)
		status = s.itemUpdate(d, changes)
	})
	return status
}

func (r *realSystem) Delete(q Item) int32 {
	s := table()
	var status int32
	objcx.WithPool(func() {
		d := r.query(Item{Service: q.Service, Account: q.Account, Generic: q.Generic})
		defer objcx.Release(d)
		status = s.itemDelete(d)
	})
	return status
}
