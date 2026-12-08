"""Build the school title font from Source Han Serif SC SemiBold.

The subset follows the 2013 General Standard Chinese Characters table (8105 characters)
plus ASCII and common CJK punctuation, so page text does not need a manual re-subset.
"""

import argparse
from pathlib import Path

from fontTools import subset
from fontTools.ttLib import TTFont

CHARSET = Path(__file__).resolve().parent / "general-standard-chinese.txt"
EXTRA = "".join(chr(c) for c in range(0x20, 0x7F)) + "、。；：？！（）《》“”‘’·—…「」『』【】￥"
NAMES = {
    1: "Mingde Serif Title",
    2: "SemiBold",
    3: "MingdeSerifTitle-2.003-SemiBold",
    4: "Mingde Serif Title SemiBold",
    6: "MingdeSerifTitle-SemiBold",
    16: "Mingde Serif Title",
    17: "SemiBold",
}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path, help="SourceHanSerifCN-SemiBold.otf (Adobe 2.003R)")
    args = parser.parse_args()
    root = Path(__file__).resolve().parent.parent
    font = TTFont(args.source)
    if font["OS/2"].usWeightClass != 600 or "Source Han Serif" not in font["name"].getDebugName(1):
        raise ValueError("Expected Source Han Serif SemiBold")

    characters = {line.strip() for line in CHARSET.read_text(encoding="utf-8").splitlines() if line.strip()}
    characters.update(EXTRA)
    if len(characters) < 8000:
        raise ValueError(f"Character table is incomplete: {len(characters)} characters")
    codepoints = {ord(char) for char in characters}
    absent = codepoints - font.getBestCmap().keys()
    if absent:
        raise ValueError(f"Source font is missing characters: {''.join(map(chr, sorted(absent)))[:50]}")

    options = subset.Options()
    options.layout_features = ["*"]
    options.name_IDs = ["*"]
    options.name_languages = ["*"]
    processor = subset.Subsetter(options=options)
    processor.populate(unicodes=sorted(codepoints))
    processor.subset(font)

    # Rename the modified font while retaining Adobe's copyright and OFL notice.
    for record in font["name"].names:
        if record.nameID in NAMES:
            record.string = NAMES[record.nameID].encode(record.getEncoding())
    if "CFF " in font:
        cff = font["CFF "].cff
        cff.fontNames = [NAMES[6]]
        cff.topDictIndex[0].FamilyName = NAMES[1]
        cff.topDictIndex[0].FullName = NAMES[4]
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
