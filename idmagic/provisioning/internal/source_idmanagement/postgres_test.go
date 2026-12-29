package source_idmanagement_test

import (
	"os"
	"testing"

	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }
