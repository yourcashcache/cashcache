{ pkgs ? import <nixpkgs> {} }:

pkgs.mkShell {
  buildInputs = with pkgs; [
    go
    nodejs_24
    git
  ];

  shellHook = ''
    echo "CashCache dev shell ready (go $(go version | awk '{print $3}'), node $(node --version))"
  '';
}
