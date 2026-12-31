# Homebrew formula for the macOS collector and its privileged reader.
#
# Lives at packaging/homebrew/Formula/ so a tap is a checkout of this
# directory (github.com/randomizedcoder/homebrew-xtcp2, Formula/ = this
# directory). Until that tap exists:
#
#   brew install --build-from-source <this directory>/Formula/xtcp2-macd.rb
#   sudo brew services start xtcp2-macd
#   xtcp2-mac -daemon /var/run/xtcp2-macd.sock -count 1 -marshal summary
#
# `sudo brew services`: the daemon must run as root to read
# net.inet.tcp.pcblist_n (macOS 27 hides the list from everyone else), and
# `sudo brew services` is the one form of sudo brew that Homebrew supports:
# it installs the launchd job in the system domain. Without sudo the job
# runs as the user, the daemon logs "not running as root", and every poll
# reports an empty list.
#
# The tag must exist for `brew install` to fetch a release; `brew audit`
# also wants `revision` filled in (the commit the tag points at).
class Xtcp2Macd < Formula
  desc "Privileged reader of net.inet.tcp.pcblist_n for the xtcp2-mac collector"
  homepage "https://github.com/randomizedcoder/xtcp2"
  url "https://github.com/randomizedcoder/xtcp2.git", tag: "v0.2.1"
  license "MIT"

  livecheck do
    url :stable
    regex(/^v?(\d+(?:\.\d+)+)$/i)
  end

  depends_on "go" => :build
  depends_on :macos

  def install
    ENV["CGO_ENABLED"] = "0"
    # Same ldflags as nix/lib/mkGoBinary.nix: the binaries report their
    # version with -version.
    ldflags = "-s -w -X main.version=#{version}"
    %w[xtcp2-macd xtcp2-mac].each do |name|
      system "go", "build", *ldflags.split, "-o", bin/name, "./cmd/#{name}"
    end
  end

  # The launchd job, for `brew services`. The socket is root-owned, in the
  # admin group, mode 0660; xtcp2-mac connects to it as any admin user.
  service do
    run [opt_bin/"xtcp2-macd", "-socket", "/var/run/xtcp2-macd.sock", "-allow-group", "admin"]
    keep_alive true
    process_type :background
    working_dir var
    log_path var/"log/xtcp2-macd.log"
    error_log_path var/"log/xtcp2-macd.log"
  end

  test do
    assert_match "xtcp2-macd #{version}", shell_output("#{bin}/xtcp2-macd -version")
    assert_match "--allow-group", shell_output("#{bin}/xtcp2-macd -help 2>&1")
  end
end
