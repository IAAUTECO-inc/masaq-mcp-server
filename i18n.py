import json
import os

_translations = {}
_current_language = "en"

def load_language(lang: str):
    """Charge un fichier de langue depuis le répertoire 'locale'."""
    global _translations, _current_language
    _current_language = lang
    path = os.path.join("locale", f"{lang}.json")
    try:
        with open(path, "r", encoding="utf-8") as f:
            _translations = json.load(f)
    except FileNotFoundError:
        print(f"Warning: Language file not found for '{lang}'. Falling back to keys.")
        _translations = {}

def get_text(key: str, *args):
    """Récupère une chaîne de caractères traduite par sa clé."""
    text = _translations.get(key, key)
    if args:
        return text.format(*args)
    return text