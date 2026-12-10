class Broomstick < Formula
  desc "Inspect disk usage and preview cleanup on macOS"
  homepage "https://github.com/TimMikeladze/broomstick"

  if Homebrew::SimulateSystem.current_arch == :arm
    url "https://github.com/TimMikeladze/broomstick/releases/download/v0.3.0/broomstick-v0.3.0-macos-arm64.tar.gz"
    sha256 "ed449f50ad4979ca78617bd741b276aa4a0921c0226284998ed52b31855cc591"
  else
    url "https://github.com/TimMikeladze/broomstick/releases/download/v0.3.0/broomstick-v0.3.0-macos-x86_64.tar.gz"
    sha256 "da9356c5165a1dcd101b266ecfc91d9e1ac501ddac3159a7fecea15137b00375"
  end

  depends_on macos: :ventura

  def install
    bin.install "broomstick"
  end

  test do
    assert_match "Usage: broomstick", shell_output("#{bin}/broomstick --help")
  end
end
