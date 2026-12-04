let
  pkgs = import <nixpkgs> {
    config.allowUnfree = true;
    config.android_sdk.accept_license = true;
  };
  android = pkgs.androidenv.composeAndroidPackages {
    platformVersions = [ "35" ];
    buildToolsVersions = [ "37.0.0" ];
    includeNDK = true;
  };
in
pkgs.mkShell {
  packages = with pkgs; [
    go jdk21 gcc android-tools android.androidsdk
    bashInteractive coreutils util-linux python3 git curl unzip ripgrep gnutar gawk
  ];
  JAVA_HOME = pkgs.jdk21.home;
  ANDROID_HOME = "${android.androidsdk}/libexec/android-sdk";
  ANDROID_NDK_HOME = "${android.androidsdk}/libexec/android-sdk/ndk-bundle";
  shellHook = ''
    export ANDROID_SDK_ROOT="$ANDROID_HOME"
    export GRADLE_USER_HOME="''${GRADLE_USER_HOME:-/tmp/bench-zk-ban-worker-gradle}"
    export GOCACHE="''${GOCACHE:-/tmp/bench-zk-ban-go-cache}"
    if [ "''${BENCH_AUTORUN:-1}" = 1 ]; then
      bash "${toString ./.}/run-benchmarks.sh" || exit $?
    fi
  '';
}
