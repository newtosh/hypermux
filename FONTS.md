# Font Requirements

HyperMux requires a [Nerd Font](https://www.nerdfonts.com/) patched font with ligature support for proper UI rendering. The application uses special glyphs and symbols that are only available in Nerd Fonts.

## Why Nerd Fonts?

Nerd Fonts are patched fonts that include additional glyphs and icons from popular icon sets. HyperMux uses these symbols throughout the UI for:

- Status indicators ( for success,  for errors)
- Link indicators () for global prompt mode
- File operation icons
- Other UI elements

## Installation

### Quick Install (Recommended)

1. **Download a Nerd Font** from [nerdfonts.com](https://www.nerdfonts.com/font-downloads)

Recommended fonts:

- [JetBrains Mono Nerd Font](https://www.nerdfonts.com/font-downloads) - Clean, modern coding font
- [Fira Code Nerd Font](https://www.nerdfonts.com/font-downloads) - Popular with great ligatures
- [Cascadia Code Nerd Font](https://www.nerdfonts.com/font-downloads) - Microsoft's coding font
- [Hack Nerd Font](https://www.nerdfonts.com/font-downloads) - Designed for source code

2. **Install the font on your system**

**macOS:**

```bash
# Download and extract the font
cd ~/Downloads
curl -OL https://github.com/ryanoasis/nerd-fonts/releases/latest/download/JetBrainsMono.zip
unzip JetBrainsMono.zip -d JetBrainsMono
# Double-click the .ttf files to install, or:
cp JetBrainsMono/*.ttf ~/Library/Fonts/
```

**Linux:**

```bash
# Download and install
mkdir -p ~/.local/share/fonts
cd ~/.local/share/fonts
curl -OL https://github.com/ryanoasis/nerd-fonts/releases/latest/download/JetBrainsMono.zip
unzip JetBrainsMono.zip
rm JetBrainsMono.zip
fc-cache -fv
```

**Windows:**

```powershell
# Download the font, then right-click .ttf files and select "Install"
# Or use Chocolatey:
choco install nerd-fonts-jetbrainsmono
```

3. **Configure your terminal**

Set your terminal to use the installed Nerd Font:

**iTerm2 (macOS):**

- Preferences → Profiles → Text → Font → Select "JetBrainsMono Nerd Font"

**Terminal.app (macOS):**

- Preferences → Profiles → Font → Change → Select "JetBrainsMono Nerd Font"

**GNOME Terminal (Linux):**

- Preferences → Profiles → Select profile → Text → Custom font → Select "JetBrainsMono Nerd Font"

**Alacritty:**

```yaml
# ~/.config/alacritty/alacritty.yml
font:
  normal:
    family: "JetBrainsMono Nerd Font"
  size: 12.0
```

**Kitty:**

```conf
# ~/.config/kitty/kitty.conf
font_family JetBrainsMono Nerd Font
font_size 12.0
```

**Windows Terminal:**

```json
// settings.json
{
    "profiles": {
        "defaults": {
            "font": {
                "face": "JetBrainsMono Nerd Font"
            }
        }
    }
}
```

**VS Code Terminal:**

```json
// settings.json
{
    "terminal.integrated.fontFamily": "JetBrainsMono Nerd Font"
}
```

## Verify Installation

After configuring your terminal, verify the font is working by running:

```bash
echo " Check  Error  Link  Package  Wrench  Palette  Broom  Test"
```

You should see properly rendered icons instead of empty boxes or question marks.

## Troubleshooting

### Icons appear as boxes or question marks

**Solution:** Your terminal is not using a Nerd Font. Follow the configuration steps above.

### Font looks different than expected

**Solution:** Some Nerd Fonts have multiple variants (Regular, Mono, Propo). Try the "Mono" variant:

- JetBrainsMono Nerd Font Mono
- FiraCode Nerd Font Mono

### Symbols are misaligned

**Solution:** Ensure ligature support is enabled in your terminal. Some terminals require explicit configuration:

**VS Code:**

```json
{
    "terminal.integrated.fontLigatures": true
}
```

**Kitty:**

```conf
disable_ligatures never
```

### Still having issues?

1. Confirm the font is installed: Check your system's font directory
2. Restart your terminal application after font installation
3. Try a different Nerd Font - some work better with certain terminals
4. Check terminal logs for font-related warnings

## Font Variants

Nerd Fonts come in several variants:

- **Regular/Normal** - Standard weight, good for most use
- **Mono** - Fixed-width optimized for terminals (recommended)
- **Propo** - Proportional width
- **Light/Bold** - Different weights

For HyperMux, use the **Mono** variant for best results.

## Alternative Fonts

If JetBrains Mono doesn't suit your preference, these alternatives work well:

- **FiraCode Nerd Font** - Excellent ligature support
- **Cascadia Code Nerd Font** - Clean, modern aesthetic
- **Hack Nerd Font** - Optimized for code readability
- **Source Code Pro Nerd Font** - Adobe's coding font
- **Inconsolata Nerd Font** - Compact and clear
- **DejaVu Sans Mono Nerd Font** - Wide character support

All fonts must be the **Nerd Font patched version** to display HyperMux's UI correctly.

## Resources

- [Nerd Fonts Official Site](https://www.nerdfonts.com/)
- [Nerd Fonts GitHub](https://github.com/ryanoasis/nerd-fonts)
- [Nerd Fonts Cheat Sheet](https://www.nerdfonts.com/cheat-sheet) - Browse all available icons
- [Programming Fonts Test Site](https://www.programmingfonts.org/) - Preview different fonts

## License

Nerd Fonts are open source. Each font retains its original license (typically OFL or MIT). See individual font licenses for details.
