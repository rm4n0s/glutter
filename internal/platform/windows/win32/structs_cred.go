package win32

// Credential is the Go mirror of CREDENTIALW, a credential of Credential Manager (CredWriteW, CredReadW, CredEnumerateW). The layout
// test of this package checks it against the mingw-w64 headers.
//
// Flutter: no counterpart
type Credential struct {
	Flags              uint32   `c:"Flags"`
	Type               uint32   `c:"Type"`
	TargetName         *uint16  `c:"TargetName"`
	Comment            *uint16  `c:"Comment"`
	LastWritten        FileTime `c:"LastWritten"`
	CredentialBlobSize uint32   `c:"CredentialBlobSize"`
	CredentialBlob     *byte    `c:"CredentialBlob"`
	Persist            uint32   `c:"Persist"`
	AttributeCount     uint32   `c:"AttributeCount"`
	Attributes         uintptr  `c:"Attributes"`
	TargetAlias        *uint16  `c:"TargetAlias"`
	UserName           *uint16  `c:"UserName"`
}

// FileTime is the Go mirror of FILETIME: 100-nanosecond intervals since 1601, in two halves.
//
// Flutter: no counterpart
type FileTime struct {
	LowDateTime  uint32 `c:"dwLowDateTime"`
	HighDateTime uint32 `c:"dwHighDateTime"`
}

// The values of Credential Manager that the secret store uses; the layout test checks them against the headers, but for
// CredMaxCredentialBlobSize.
const (
	// CredTypeGeneric is CRED_TYPE_GENERIC, a credential that only the program that wrote it reads.
	//
	// Flutter: no counterpart
	CredTypeGeneric = 1
	// CredPersistLocalMachine is CRED_PERSIST_LOCAL_MACHINE: the credential stays after a log off, on this computer only.
	//
	// Flutter: no counterpart
	CredPersistLocalMachine = 2
	// CredMaxCredentialBlobSize is CRED_MAX_CREDENTIAL_BLOB_SIZE, the most bytes a credential's secret can have (2,560), as the
	// Windows SDK has it since Windows 7 (5*512). mingw-w64's wincred.h still has the older 512, so the layout test does not check
	// it.
	//
	// Flutter: no counterpart
	CredMaxCredentialBlobSize = 5 * 512
	// ErrorNotFound is ERROR_NOT_FOUND, the error of CredReadW, CredEnumerateW and CredDeleteW when there is no credential.
	//
	// Flutter: no counterpart
	ErrorNotFound = 1168
	// ErrorNoSuchLogonSession is ERROR_NO_SUCH_LOGON_SESSION: the session has no profile to keep credentials in (a service).
	//
	// Flutter: no counterpart
	ErrorNoSuchLogonSession = 1312
)
