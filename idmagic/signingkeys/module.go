// Package signingkeys composes the SigningKeys module.
package signingkeys

import signingports "github.com/ambi/idmagic/idmagic/signingkeys/ports"

type Module struct {
	KeyStore signingports.KeyStore
}
