package main

import (
	"os"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/cmd/nsgo/apk"
)

func TestSDKManifestRetainsServiceAndSigningApplicationIdentity(t *testing.T) {
	template, err := os.ReadFile("../../native/android/AndroidManifest.xml")
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := prepareSDKManifest(template, apk.Manifest{Package: "ai.goswarm.app", Label: "Goswarm & Agents", VersionName: "0.1.0-rc.21", VersionCode: 121, Permissions: []string{"android.permission.CAMERA", "android.permission.POST_NOTIFICATIONS"}})
	if err != nil {
		t.Fatal(err)
	}
	text := string(manifest)
	for _, required := range []string{`android:launchMode="singleTask"`, `android:scheme="ai.goswarm.app"`, `android.intent.category.BROWSABLE`, `package="ai.goswarm.app"`, `android:versionCode="121"`, `android:foregroundServiceType="connectedDevice"`, `android:stopWithTask="true"`, `android:authorities="ai.goswarm.app.nsgo.files"`, `android:label="Goswarm &amp; Agents"`} {
		if !strings.Contains(text, required) {
			t.Fatalf("missing SDK manifest field %s", required)
		}
	}
	if !strings.Contains(text, `<uses-permission android:name="android.permission.REQUEST_INSTALL_PACKAGES"`) {
		t.Fatal("opening a downloaded APK requires the installation source declaration")
	}
	if strings.Count(text, `android:name="android.permission.POST_NOTIFICATIONS"`) != 1 {
		t.Fatal("duplicated notification permission")
	}
}
