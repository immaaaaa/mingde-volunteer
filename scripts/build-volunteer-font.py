"""Build the school title font with FontTools from Source Han Serif SC SemiBold."""

import argparse
from pathlib import Path

from fontTools import subset
from fontTools.ttLib import TTFont


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path, help="SourceHanSerifSC-SemiBold.otf (Adobe 2.003)")
    args = parser.parse_args()
    root = Path(__file__).resolve().parent.parent
    font = TTFont(args.source)
    if font["OS/2"].usWeightClass != 600 or "Source Han Serif" not in font["name"].getDebugName(1):
        raise ValueError("Expected Source Han Serif SC SemiBold")

    codepoints = set(range(0x20, 0x7F))
    codepoints.update(map(ord, "、。；：？！（）《》“”‘’·—…"))
    for source in (root / "web/src/pages").glob("Volunteer*.tsx"):
        codepoints.update(ord(char) for char in source.read_text(encoding="utf-8") if 0x3400 <= ord(char) <= 0x9FFF)
    missing = codepoints - font.getBestCmap().keys()
    if missing:
        raise ValueError(f"Source font is missing characters: {''.join(map(chr, sorted(missing)))}")

    options = subset.Options()
    options.name_IDs = ["*"]
    options.name_languages = ["*"]
    processor = subset.Subsetter(options=options)
    processor.populate(unicodes=codepoints)
    processor.subset(font)
    # Rename the modified font while retaining Adobe's copyright and OFL notice.
    names = {1: "Mingde Serif Title", 2: "SemiBold", 3: "MingdeSerifTitle-2.003-SemiBold", 4: "Mingde Serif Title SemiBold", 6: "MingdeSerifTitle-SemiBold", 16: "Mingde Serif Title", 17: "SemiBold"}
    for record in font["name"].names:
        if record.nameID in names:
            record.string = names[record.nameID].encode(record.getEncoding())
    if "CFF " in font:
        cff = font["CFF "].cff
        cff.fontNames = [names[6]]
        cff.topDictIndex[0].FamilyName = names[1]
        cff.topDictIndex[0].FullName = names[4]
    font.flavor = "woff2"
    target = root / "web/src/assets/fonts/mingde-title-serif.woff2"
    target.parent.mkdir(parents=True, exist_ok=True)
    font.save(target)
    actual = TTFont(target)
    if not codepoints.issubset(actual.getBestCmap()):
        raise ValueError("Generated font did not retain all requested characters")
    print(f"Generated {target.name}: {len(actual.getBestCmap())} characters, {target.stat().st_size} bytes")


if __name__ == "__main__":
    main()
