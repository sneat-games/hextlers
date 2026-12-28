package conquestor

import "github.com/sneat-games/hextlers/packs"

type Report = packs.Report

func Validate() (Report, error) {
	return baseline.Validate("attack")
}
