package sharedresource_test

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestSharedResource(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "SharedResource Suite")
}
