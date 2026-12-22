#!/usr/bin/env python3
"""
Exportador canônico de Itens, Ícones e Tabelas de Drop do Wonder King (Frente 2).

Fontes canônicas (SoT):
  - shared/data/items.json (baseitemdata.dat)
  - shared/data/skills.json (basemagicdata.dat — cura de poções e buffs)
  - shared/data/npcs.json (basenpcdata.dat — drops e Zed dos monstros)
  - shared/data/shops.json (baseshopdata.dat — preços de compra em lojas NPC)
  - shared/data/anti_p2w_exclusions.json (política anti-P2W estrita)
  - shared/data/server_rules_social_infra.json (Monster Book cards & sets)
  - shared/data/maps/map_300..315.json (spawns de Elgale)
  - wonder-world/shared/data/{starter_items,npcs_tutorial,paperdoll_catalog}.json
  - render/extracted-2010/itempic_tiles/ (fallback render/extracted/itempic_tiles/)

Saídas exclusivas da Frente 2:
  - wonder-world/shared/data/items_catalog.json
  - wonder-world/shared/data/drop_tables.json
  - wonder-world/client/assets/items/*.png + zed_coin_anim.tres
"""

from __future__ import annotations

import json
import math
import os
import re
import shutil
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

from PIL import Image

GAME_ROOT = Path(__file__).resolve().parents[1]
REPO_ROOT = Path(os.environ.get("WK_RESEARCH_ROOT", str(GAME_ROOT.parent / "wonder-king")))
CANON_DATA = REPO_ROOT / "shared" / "data"
WW_SHARED_DATA = GAME_ROOT / "shared" / "data"
CLIENT_ITEMS_DIR = GAME_ROOT / "client" / "assets" / "items"
TILES_2010 = REPO_ROOT / "render" / "extracted-2010" / "itempic_tiles"
TILES_2009 = REPO_ROOT / "render" / "extracted" / "itempic_tiles"

ITEM_ID_ZED = 435

# Lojas de Elgale (Mapas 302 e 303 + Jena 554)
ELGALE_SHOP_NPC_IDS = (9, 10, 11, 298, 529, 537, 554)

# Tipos de itens clássicos sempre incluídos (quando não-Cash e não-excluídos)
ALWAYS_INCLUDE_TYPES = {
    19,   # Consumable
    20,   # Consumable_Buff
    21,   # Special_Use (Town Scroll, etc.)
    22,   # Arrow
    23,   # Materials_Crafting
    27,   # ThrowingStars
    32,   # Bullet
    37,   # Spirit_Bomb
    38,   # Majeong_Bomb
    41,   # Consumable_Heal
    42,   # Fuel
    50,   # Weapon_Stone
    51,   # Armor_Stone
    56,   # Anti_Debuff
    96,   # Pickaxe
    100,  # Monster_Card
}

# Tipos estritamente bloqueados pela política anti-P2W / anti-idle
FORBIDDEN_TYPES = {
    0,    # Disabled
    59,   # Store_Stall (cash permit)
    101,  # Gold_Pickaxe (cash)
    102,  # Silver_Pickaxe (cash)
    103,  # Super_Pet_Food (cash)
    104,  # Super_Fuel (cash)
    105,  # Option_Stone_Weap (cash)
    106,  # Option_Stone_Armo (cash)
    107,  # Mini_Game_Token
    111,  # Gender_Change (cash)
}

# Mapeamento slot_no -> equip_slot canônico
SLOT_NO_TO_EQUIP_SLOT = {
    1: "hat",
    2: "shirt",
    3: "weapon",
    4: "gloves",
    5: "pants",
    6: "shoes",
    7: "charm",
    8: "earrings",
    9: "necklace",
    10: "ring",
    11: "bracelet",
    12: "hair",
    13: "face",
    14: "cape",
    15: "shield",
    16: "mount",
    19: "charm",
}

TYPE_TO_EQUIP_SLOT_FALLBACK = {
    1: "weapon",
    3: "weapon",
    4: "weapon",
    5: "hat",
    6: "shirt",
    7: "gloves",
    8: "pants",
    9: "shoes",
    10: "cape",
    12: "hair",
    13: "face",
    14: "earrings",
    15: "necklace",
    16: "bracelet",
    17: "ring",
    18: "glasses",
    26: "shield",
    28: "weapon",
    29: "mount",
    31: "weapon",
    33: "weapon",
    34: "weapon",
    35: "weapon",
    36: "weapon",
    55: "shirt",
}

# Nomes PT-BR exatos (glossario-ptbr.md + br_localization + curadoria clássica)
EXACT_NAME_PTBR: dict[int, str] = {
    435: "Zed",
    # Armas iniciais
    70: "Porrete de Madeira",
    150: "Cajado Gasto",
    218: "Adaga Enferrujada",
    299: "Arco Gasto",
    # Roupas iniciais
    49: "Camiseta Branca",
    50: "Camiseta Cinza",
    51: "Camiseta Amarela",
    52: "Camiseta Branca (F)",
    53: "Camiseta Cinza (F)",
    54: "Camiseta Amarela (F)",
    55: "Shorts de Algodão",
    56: "Shorts de Algodão Azul",
    57: "Shorts de Algodão Escuro",
    58: "Shorts de Algodão (F)",
    59: "Shorts de Algodão Azul (F)",
    60: "Shorts de Algodão Claro (F)",
    61: "Chinelos de Couro",
    62: "Sapatos de Couro",
    63: "Botas de Pano",
    64: "Sandálias de Couro",
    65: "Sapatilhas de Couro",
    66: "Sapatilhas Simples",
    67: "Luvas de Algodão",
    146: "Escudo de Couro",
    188: "Chapéu de Aprendiz",
    # Poções & Consumíveis
    380: "Poção de PV (P)",
    381: "Poção de PM (P)",
    382: "Poção Verde (P)",
    383: "Poção de PV (M)",
    384: "Poção de PM (M)",
    385: "Poção Verde (M)",
    386: "Poção de PV (G)",
    136: "Poção de PV (G)",
    139: "Poção de PM (G)",
    142: "Poção de PV (GG)",
    157: "Mega Poção de PV (G)",
    159: "Poção de PM (GG)",
    163: "Mega Poção de PM (G)",
    410: "Bolinho de Arroz com Mel",
    432: "Pergaminho da Cidade",
    1032: "Antídoto",
    4413: "Poção de PV (P) [Treino]",
    # Munições & Utilidades
    305: "Flecha",
    929: "Flecha Antiga",
    224: "Estrela Ninja",
    2261: "Bala de Rifle",
    1737: "Bala Comum",
    2242: "Bomba Espiritual [Baixa]",
    2245: "Bomba Majeong [Baixa]",
    2247: "Bomba Majeong [Alta]",
    3944: "Combustível de Montaria",
    250: "Livro de Receitas",
    436: "Picareta",
    1284: "Pedra de Arma (Baixa)",
    1285: "Pedra de Arma (Média)",
    1286: "Pedra de Arma (Alta)",
    1287: "Pedra de Armadura (Baixa)",
    1288: "Pedra de Armadura (Média)",
    1289: "Pedra de Armadura (Alta)",
    # Drops & Missões de Elgale
    4197: "Pigmento Amarelo",
    4198: "Pigmento Rosa",
    4199: "Pigmento Azul",
    4414: "Confirmação de Loa",
    387: "Maçã",
    115: "Cenoura",
    4932: "Semente de Cenoura",
    1373: "Tecido de Seda",
    4434: "Pelo de Coelho da Páscoa",
    1027: "Ovo de Páscoa",
    400: "Couro Cru",
    1045: "Pelo de Coelho",
    1026: "Cristal de Orvalho",
    952: "Asas de Fada",
    4933: "Folha de Eremita",
    4087: "Máscara de Tigre (M)",
    4088: "Máscara de Tigre (F)",
    4089: "Essência de Tigre",
    4483: "Suco de Maçã",
    4486: "Suco de Laranja",
    4489: "Suco de Uva",
    # Cartas de Monstro (27 canônicas)
    4480: "Carta de Puma A",
    4481: "Carta de Puma B",
    4482: "Carta de Puma C",
    4500: "Carta de Pônei A",
    4501: "Carta de Pônei B",
    4502: "Carta de Pônei C",
    4503: "Carta de Abelha A",
    4504: "Carta de Abelha B",
    4505: "Carta de Abelha C",
    4518: "Carta de Hafen A",
    4519: "Carta de Hafen B",
    4520: "Carta de Hafen C",
    4797: "Carta de Chups A",
    4798: "Carta de Chups B",
    4799: "Carta de Chups C",
    4800: "Carta de Mulher Furiosa A",
    4801: "Carta de Mulher Furiosa B",
    4802: "Carta de Mulher Furiosa C",
    4836: "Carta de Chubby A",
    4837: "Carta de Chubby B",
    4838: "Carta de Chubby C",
    4506: "Carta de Chefe: Mark",
    4507: "Carta de Chefe: Rambong",
    4508: "Carta de Chefe: Falcão Lind",
    4833: "Carta de Chefe: Haechi",
    4834: "Carta de Chefe: Tartaruga Monstro",
    4835: "Carta de Chefe: Cutelo Magro",
}

EXACT_DESC_PTBR: dict[int, str] = {
    435: "Moeda corrente de Wonder King. Usada em lojas, aprimoramentos e negociações.",
    70: "Porrete de madeira simples entregue a novos Espadachins em Elgale.",
    150: "Cajado de treino entregue a novos Magos para canalizar magias básicas.",
    218: "Adaga leve entregue a novos Ladinos para golpes rápidos.",
    299: "Arco de treino entregue a novos Batedores. Requer flechas equipadas.",
    380: "Recupera 50 de PV instantaneamente.",
    381: "Recupera 50 de PM instantaneamente.",
    382: "Aumenta a velocidade de movimento em +1 por 200 segundos.",
    383: "Recupera 150 de PV instantaneamente.",
    384: "Recupera 150 de PM instantaneamente.",
    385: "Aumenta a velocidade de movimento em +1 por 300 segundos.",
    432: "Teleporta o personagem para a vila segura mais próxima.",
    1032: "Remove efeitos negativos de veneno e debuffs leves.",
    4413: "Poção de PV de treinamento vendida por Jena. Recupera 50 de PV.",
    4414: "Selo assinado por Loa comprovando a conclusão do treinamento em Elgale.",
    4197: "Pigmento dourado coletado de Pumas Amarelos em Elgale.",
    4198: "Pigmento rosado coletado de Pumas Vermelhos em Elgale.",
    4199: "Pigmento azulado coletado de Pumas Azuis em Elgale.",
    305: "Flechas afiadas usadas por Batedores com arcos.",
    224: "Estrelas de arremesso usadas por Ladinos.",
    2261: "Munição padrão para rifles e pistolas.",
    436: "Ferramenta usada para minerar minérios na Mina de Elgale.",
    1284: "Pedra clássica usada para encantar armas de nível baixo.",
    1285: "Pedra clássica usada para encantar armas de nível médio.",
    1286: "Pedra clássica usada para encantar armas de nível alto.",
    1287: "Pedra de aprimoramento para armaduras de nível baixo.",
    1288: "Pedra de aprimoramento para armaduras de nível médio.",
    1289: "Pedra de aprimoramento para armaduras de nível alto.",
    387: "Maçã fresca colhida nas fazendas de Elgale.",
    115: "Cenoura crocante cultivada na Fazenda de Elgale.",
    4932: "Semente de cenoura derrubada pelo Homem-Cenoura.",
    4087: "Máscara festiva de tigre encontrada em baús de Elgale.",
    4088: "Máscara festiva de tigre encontrada em baús de Elgale.",
    4089: "Essência brilhante deixada por estátuas e baús de Elgale.",
}

# Regras de tradução lexical EN -> PT-BR para equipamentos e consumíveis genéricos
WORD_REPLACEMENTS = [
    ("Mega HP Potion", "Mega Poção de PV"),
    ("Mega MP Potion", "Mega Poção de PM"),
    ("HP Potion", "Poção de PV"),
    ("MP Potion", "Poção de PM"),
    ("Green Potion", "Poção Verde"),
    ("Blue Potion", "Poção Azul"),
    ("Red Potion", "Poção Vermelha"),
    ("White Potion", "Poção Branca"),
    ("Orange Potion", "Poção Laranja"),
    ("Recovery Potion", "Poção de Recuperação"),
    ("Weapon Stone", "Pedra de Arma"),
    ("Armor Stone", "Pedra de Armadura"),
    ("Town Scroll", "Pergaminho da Cidade"),
    ("Return Scroll", "Pergaminho de Retorno"),
    ("Swordsman", "Espadachim"),
    ("Apprentice", "Aprendiz"),
    ("Beginner", "Iniciante"),
    ("Novice", "Novato"),
    ("Training", "de Treino"),
    ("Wooden", "de Madeira"),
    ("Bronze", "de Bronze"),
    ("Iron", "de Ferro"),
    ("Steel", "de Aço"),
    ("Silver", "de Prata"),
    ("Golden", "Dourado"),
    ("Gold", "de Ouro"),
    ("Copper", "de Cobre"),
    ("Leather", "de Couro"),
    ("Cotton", "de Algodão"),
    ("Cloth", "de Pano"),
    ("Silk", "de Seda"),
    ("Rusty", "Enferrujada"),
    ("Shabby", "Gasto"),
    ("Short", "Curta"),
    ("Long", "Longa"),
    ("Broad", "Larga"),
    ("Great", "Grande"),
    ("Twin", "Gêmea"),
    ("Double", "Dupla"),
    ("Heavy", "Pesado"),
    ("Light", "Leve"),
    ("Hard", "Reforçado"),
    ("Soft", "Macio"),
    ("Battle", "de Batalha"),
    ("Combat", "de Combate"),
    ("Knight", "Cavaleiro"),
    ("Warrior", "Guerreiro"),
    ("Guard", "da Guarda"),
    ("Hunter", "Caçador"),
    ("Ranger", "Patrulheiro"),
    ("Mage", "Mago"),
    ("Wizard", "Feiticeiro"),
    ("Priest", "Sacerdote"),
    ("Thief", "Ladino"),
    ("Assassin", "Assassino"),
    ("Rogue", "Renegado"),
    ("Scout", "Batedor"),
    ("Archer", "Arqueiro"),
    ("Gunner", "Pistoleiro"),
    ("Sword", "Espada"),
    ("Blade", "Lâmina"),
    ("Saber", "Sabre"),
    ("Dagger", "Adaga"),
    ("Knife", "Faca"),
    ("Katar", "Katar"),
    ("Bracer", "Braçadeira"),
    ("Staff", "Cajado"),
    ("Wand", "Varinha"),
    ("Rod", "Cetro"),
    ("Club", "Porrete"),
    ("Mace", "Maça"),
    ("Axe", "Machado"),
    ("Spear", "Lança"),
    ("Bow", "Arco"),
    ("Crossbow", "Besta"),
    ("Rifle", "Rifle"),
    ("Gun", "Pistola"),
    ("Shooter", "Disparador"),
    ("Shield", "Escudo"),
    ("Buckler", "Broquel"),
    ("Helmet", "Elmo"),
    ("Helm", "Elmo"),
    ("Hat", "Chapéu"),
    ("Cap", "Boné"),
    ("Hood", "Capuz"),
    ("Bandana", "Bandana"),
    ("Crown", "Coroa"),
    ("Circlet", "Tiara"),
    ("Armor", "Armadura"),
    ("Mail", "Cota de Malha"),
    ("Plate", "Peitoral"),
    ("Tunic", "Túnica"),
    ("Robe", "Manto"),
    ("Coat", "Casaco"),
    ("Jacket", "Jaqueta"),
    ("Vest", "Colete"),
    ("Shirt", "Camisa"),
    ("T-Shirt", "Camiseta"),
    ("Top", "Blusa"),
    ("Suit", "Traje"),
    ("Pants", "Calça"),
    ("Trousers", "Calças"),
    ("Shorts", "Shorts"),
    ("Skirt", "Saia"),
    ("Leggings", "Perneiras"),
    ("Greaves", "Grevas"),
    ("Gloves", "Luvas"),
    ("Gauntlets", "Manoplas"),
    ("Mittens", "Mitênes"),
    ("Boots", "Botas"),
    ("Shoes", "Sapatos"),
    ("Sandals", "Sandálias"),
    ("Slippers", "Chinelos"),
    ("Cape", "Capa"),
    ("Cloak", "Manto"),
    ("Mantle", "Manto"),
    ("Wings", "Asas"),
    ("Earrings", "Brincos"),
    ("Earring", "Brinco"),
    ("Necklace", "Colar"),
    ("Pendant", "Pingente"),
    ("Amulet", "Amuleto"),
    ("Ring", "Anel"),
    ("Bracelet", "Bracelete"),
    ("Glasses", "Óculos"),
    ("Goggles", "Óculos de Proteção"),
    ("Hair", "Cabelo"),
    ("Eyes", "Rosto"),
    ("Arrow", "Flecha"),
    ("Bullet", "Bala"),
    ("Star", "Estrela"),
    ("Bomb", "Bomba"),
    ("Ore", "Minério"),
    ("Crystal", "Cristal"),
    ("Gem", "Gema"),
    ("Stone", "Pedra"),
    ("Juice", "Suco"),
    ("Bread", "Pão"),
    ("Cake", "Bolo"),
    ("Meat", "Carne"),
    ("Fish", "Peixe"),
    ("Apple", "Maçã"),
    ("Orange", "Laranja"),
    ("Grape", "Uva"),
    ("Carrot", "Cenoura"),
    ("Milk", "Leite"),
    ("Water", "Água"),
    ("Elixir", "Elixir"),
    ("Scroll", "Pergaminho"),
    ("Book", "Livro"),
    ("Recipe", "Receita"),
    ("Pickaxe", "Picareta"),
    ("Fuel", "Combustível"),
    ("Key", "Chave"),
    ("Pouch", "Bolsa"),
    ("Bag", "Saco"),
    ("Red", "Vermelho"),
    ("Blue", "Azul"),
    ("Green", "Verde"),
    ("Yellow", "Amarelo"),
    ("Pink", "Rosa"),
    ("White", "Branco"),
    ("Black", "Preto"),
    ("Purple", "Roxo"),
    ("Dark", "Sombrio"),
    ("Holy", "Sagrado"),
    ("Fire", "de Fogo"),
    ("Ice", "de Gelo"),
    ("Wind", "do Vento"),
    ("Earth", "da Terra"),
    ("(S)", "(P)"),
    ("(M)", "(M)"),
    ("(L)", "(G)"),
    ("(XL)", "(GG)"),
    ("[Low]", "[Baixo]"),
    ("[Mid]", "[Médio]"),
    ("[High]", "[Alto]"),
]

# Reuso dos 10 ícones starter já existentes em wonder-world/client/assets/items/
EXISTING_STARTER_ICONS: dict[int, str] = {
    70: "res://assets/items/starter_wooden_club.png",
    150: "res://assets/items/starter_shabby_staff.png",
    218: "res://assets/items/starter_rusty_dagger.png",
    299: "res://assets/items/starter_shabby_bow.png",
    49: "res://assets/items/starter_tshirt_white.png",
    50: "res://assets/items/starter_tshirt_grey.png",
    51: "res://assets/items/starter_tshirt_yellow.png",
    52: "res://assets/items/starter_tshirt_white.png",
    53: "res://assets/items/starter_tshirt_grey.png",
    54: "res://assets/items/starter_tshirt_yellow.png",
    55: "res://assets/items/starter_cotton_shorts.png",
    56: "res://assets/items/starter_cotton_shorts_blue.png",
    57: "res://assets/items/starter_cotton_shorts.png",
    58: "res://assets/items/starter_cotton_shorts.png",
    59: "res://assets/items/starter_cotton_shorts_blue.png",
    60: "res://assets/items/starter_cotton_shorts.png",
    61: "res://assets/items/starter_leather_slippers.png",
    62: "res://assets/items/starter_leather_slippers.png",
    63: "res://assets/items/starter_leather_slippers.png",
    64: "res://assets/items/starter_leather_slippers.png",
    65: "res://assets/items/starter_leather_slippers.png",
    66: "res://assets/items/starter_leather_slippers.png",
}

MOB_NAMES_PTBR: dict[int, str] = {
    20: "Espantalho",
    21: "Puma Amarelo",
    74: "Puma Folha",
    63: "Puma Azul",
    64: "Puma Vermelho",
    521: "Minhoca Elástica",
    545: "Homem-Cenoura",
    22: "Coelho Amarelo",
    23: "Coelho Azul",
    117: "Coelho-Cenoura",
    274: "Debiel",
    528: "Eremita",
    510: "Estátua do Tigre",
}


def load_json(path: Path) -> Any:
    with path.open("r", encoding="utf-8") as fh:
        return json.load(fh)


def is_garbled_euckr(text: str) -> bool:
    return any(ord(ch) > 127 for ch in text)


def translate_name_ptbr(item_id: int, raw_name: str, item_type: int) -> str:
    if item_id in EXACT_NAME_PTBR:
        return EXACT_NAME_PTBR[item_id]
    cleaned = raw_name.strip().lstrip("@")
    if not cleaned or is_garbled_euckr(cleaned):
        return f"Item #{item_id}"
    # Padrão de cabelo/rosto: "Swordsman Hair A"
    m_hair = re.match(r"^(Swordsman|Mage|Thief|Scout)\s+(Hair|Eyes)\s+([A-Z0-9]+)$", cleaned)
    if m_hair:
        cls_map = {"Swordsman": "Espadachim", "Mage": "Mago", "Thief": "Ladino", "Scout": "Batedor"}
        part_map = {"Hair": "Cabelo", "Eyes": "Rosto"}
        return f"{part_map[m_hair.group(2)]} de {cls_map[m_hair.group(1)]} {m_hair.group(3)}"
    out = cleaned
    for src, dst in WORD_REPLACEMENTS:
        if src.startswith("(") or src.startswith("["):
            out = out.replace(src, dst)
        else:
            out = re.sub(rf"\b{re.escape(src)}\b", dst, out)
    # Limpeza de espaços duplos
    out = re.sub(r"\s+", " ", out).strip()
    return out


def translate_desc_ptbr(
    item_id: int,
    raw_desc: str,
    category: str,
    hp_restore: int,
    mp_restore: int,
    buff_dur: int,
    is_card: bool,
    card_mob_ptbr: str,
) -> str:
    if item_id in EXACT_DESC_PTBR:
        return EXACT_DESC_PTBR[item_id]
    if is_card:
        if card_mob_ptbr:
            return (
                f"Carta ilustrada de {card_mob_ptbr}.\n"
                "Clique com o botão direito para registrar no Livro de Monstros."
            )
        return "Carta de monstro colecionável.\nClique com o botão direito para registrar no Livro de Monstros."
    if hp_restore > 0 and mp_restore > 0:
        return f"Recupera {hp_restore} de PV e {mp_restore} de PM instantaneamente."
    if hp_restore > 0:
        return f"Recupera {hp_restore} de PV instantaneamente."
    if mp_restore > 0:
        return f"Recupera {mp_restore} de PM instantaneamente."

    cleaned = raw_desc.replace("!~", "\n").replace("[Tutorial Only]", "").strip()
    if cleaned and not is_garbled_euckr(cleaned):
        # Traduções comuns de descrições canônicas
        m_spd = re.search(r"Increases movement speed by (\d+)\s*\[For (\d+) sec\.\]", cleaned, re.I)
        if m_spd:
            return f"Aumenta a velocidade de movimento em +{m_spd.group(1)} por {m_spd.group(2)} segundos."
        m_fuel = re.search(r"Recovers (\d+) Mount Fuel", cleaned, re.I)
        if m_fuel:
            return f"Restaura {m_fuel.group(1)} de combustível para montaria."
        m_rec_hp = re.search(r"Recovers (\d+)%?\s*HP", cleaned, re.I)
        if m_rec_hp:
            suffix = "%" if "%" in m_rec_hp.group(0) else ""
            return f"Recupera {m_rec_hp.group(1)}{suffix} de PV."
        m_rec_mp = re.search(r"Recovers (\d+)%?\s*MP", cleaned, re.I)
        if m_rec_mp:
            suffix = "%" if "%" in m_rec_mp.group(0) else ""
            return f"Recupera {m_rec_mp.group(1)}{suffix} de PM."
        if "nearest town" in cleaned.lower():
            return "Teleporta o personagem para a vila segura mais próxima."
        if "poison" in cleaned.lower() or "abnormal" in cleaned.lower():
            return "Remove efeitos negativos de status."
        if "mine" in cleaned.lower() and "tool" in cleaned.lower():
            return "Ferramenta usada para minerar minérios na Mina de Elgale."
        if "cookbook" in cleaned.lower():
            return "Livro de culinária com receitas secretas. Clique com o botão direito para abrir."
        if "sharp arrow" in cleaned.lower():
            return "Flecha afiada usada por Batedores com arcos."
        if "sharp star" in cleaned.lower():
            return "Estrela ninja arremessável usada por Ladinos."
        if "rifle bullet" in cleaned.lower():
            return "Munição utilizada em rifles e armas de fogo."
        if "ancient weapon" in cleaned.lower():
            return "Arma clássica de treinamento."

    if buff_dur > 0:
        return f"Concede efeito temporário de aprimoramento por {buff_dur} segundos."
    if category == "equip":
        return "Equipamento clássico forjado em Elgale."
    if category == "consume":
        return "Item consumível de suporte em aventura."
    return "Item coletado nas terras de Elgale."


def compute_sell_price(raw_item: dict[str, Any]) -> int:
    """Espelha exatamente ItemDef.SellPrice() de wonder-world/server/internal/data/catalogs.go:141-150."""
    if raw_item["id"] == ITEM_ID_ZED:
        return 0
    if raw_item.get("slot_no", 0) != 0 or raw_item.get("slot_no2", 0) != 0 or raw_item.get("type") == 47:
        lvl = float(raw_item.get("level_req", 0))
        return int(round((lvl * (lvl - 1.0) + 30.0) / 10.0)) * 10
    return 20


def resolve_category(raw_item: dict[str, Any]) -> str:
    iid = raw_item["id"]
    itype = raw_item["type"]
    if iid == ITEM_ID_ZED:
        return "zed"
    if itype == 100:
        return "card"
    if raw_item.get("slot_no", 0) != 0 or raw_item.get("slot_no2", 0) != 0:
        # Type 20 com slot 7 (ex. Charm of Tanail) é equip/amuleto; poções têm slot 0
        if itype in (19, 41, 56, 21):
            return "consume"
        return "equip"
    if itype in (19, 20, 21, 41, 42, 48, 56):
        return "consume"
    return "etc"


def resolve_equip_slot(raw_item: dict[str, Any], category: str) -> str:
    if category != "equip":
        return ""
    slot_no = int(raw_item.get("slot_no", 0))
    if slot_no in SLOT_NO_TO_EQUIP_SLOT:
        return SLOT_NO_TO_EQUIP_SLOT[slot_no]
    return TYPE_TO_EQUIP_SLOT_FALLBACK.get(int(raw_item.get("type", 0)), "")


def resolve_rarity(raw_item: dict[str, Any], category: str, is_boss_card: bool) -> str:
    if category == "zed":
        return "unique"
    if category == "card":
        return "epic" if is_boss_card else "rare"
    itype = raw_item.get("type", 0)
    if itype in (50, 51):
        return "uncommon"
    lvl = int(raw_item.get("level_req", 0))
    if category == "equip":
        if lvl >= 45:
            return "epic"
        if lvl >= 25:
            return "rare"
        if lvl >= 12:
            return "uncommon"
        return "common"
    if raw_item.get("id") in (157, 163, 4414):
        return "uncommon"
    return "common"


def find_tile_source(tile_file: str | None) -> Path | None:
    if not tile_file:
        return None
    for base in (TILES_2010, TILES_2009):
        candidate = base / tile_file
        if candidate.is_file():
            return candidate
    return None


def save_clean_icon(src: Path, dst: Path) -> None:
    """Garante PNG RGBA 32x32 nítido (pixel art) sem alterar cores."""
    if dst.exists():
        return
    with Image.open(src) as im:
        rgba = im.convert("RGBA")
        if rgba.size != (32, 32):
            rgba = rgba.resize((32, 32), Image.Resampling.NEAREST)
        rgba.save(dst, format="PNG", optimize=True)


def build_zed_assets() -> dict[str, str]:
    """Exporta saco de Zed (zed_bag.png) + 4 frames da moeda girando + SpriteFrames .tres."""
    CLIENT_ITEMS_DIR.mkdir(parents=True, exist_ok=True)
    bag_src = find_tile_source("itempic_23_r01_c14.png") or find_tile_source("itempic_4_r00_c00.png")
    assert bag_src is not None, "Sprite de saco de Zed não encontrado"
    bag_dst = CLIENT_ITEMS_DIR / "zed_bag.png"
    save_clean_icon(bag_src, bag_dst)

    coin_frames: list[Image.Image] = []
    for idx in range(4):
        src = find_tile_source(f"itempic_4_r00_c0{idx}.png")
        assert src is not None, f"Frame {idx} da moeda Zed não encontrado"
        frame_dst = CLIENT_ITEMS_DIR / f"zed_coin_{idx}.png"
        save_clean_icon(src, frame_dst)
        with Image.open(frame_dst) as im:
            coin_frames.append(im.convert("RGBA").copy())

    sheet = Image.new("RGBA", (32 * 4, 32), (0, 0, 0, 0))
    for idx, frame in enumerate(coin_frames):
        sheet.paste(frame, (idx * 32, 0))
    sheet_dst = CLIENT_ITEMS_DIR / "zed_coin_sheet.png"
    sheet.save(sheet_dst, format="PNG", optimize=True)

    tres_content = """[gd_resource type="SpriteFrames" load_steps=6 format=3]

[ext_resource type="Texture2D" path="res://assets/items/zed_coin_sheet.png" id="1_sheet"]

[sub_resource type="AtlasTexture" id="AtlasTexture_f0"]
atlas = ExtResource("1_sheet")
region = Rect2(0, 0, 32, 32)

[sub_resource type="AtlasTexture" id="AtlasTexture_f1"]
atlas = ExtResource("1_sheet")
region = Rect2(32, 0, 32, 32)

[sub_resource type="AtlasTexture" id="AtlasTexture_f2"]
atlas = ExtResource("1_sheet")
region = Rect2(64, 0, 32, 32)

[sub_resource type="AtlasTexture" id="AtlasTexture_f3"]
atlas = ExtResource("1_sheet")
region = Rect2(96, 0, 32, 32)

[resource]
animations = [{
"frames": [{
"duration": 1.0,
"texture": SubResource("AtlasTexture_f0")
}, {
"duration": 1.0,
"texture": SubResource("AtlasTexture_f1")
}, {
"duration": 1.0,
"texture": SubResource("AtlasTexture_f2")
}, {
"duration": 1.0,
"texture": SubResource("AtlasTexture_f3")
}],
"loop": true,
"name": &"spin",
"speed": 9.0
}]
"""
    tres_dst = CLIENT_ITEMS_DIR / "zed_coin_anim.tres"
    tres_dst.write_text(tres_content, encoding="utf-8")

    # Exporta ícones de fallback por categoria (reais ARGB1555 32x32)
    fallback_sources = {
        "fallback_equip.png": "itempic_1_r02_c04.png",
        "fallback_consume.png": "itempic_3_r09_c00.png",
        "fallback_etc.png": "itempic_8_r11_c02.png",
        "fallback_card.png": "itempic_20_r05_c06.png",
    }
    for fname, tile in fallback_sources.items():
        src = find_tile_source(tile)
        assert src is not None, f"Fallback tile ausente: {tile}"
        save_clean_icon(src, CLIENT_ITEMS_DIR / fname)

    return {
        "zed_bag": "res://assets/items/zed_bag.png",
        "zed_coin_0": "res://assets/items/zed_coin_0.png",
        "zed_coin_sheet": "res://assets/items/zed_coin_sheet.png",
        "zed_coin_anim": "res://assets/items/zed_coin_anim.tres",
        "fallback_equip": "res://assets/items/fallback_equip.png",
        "fallback_consume": "res://assets/items/fallback_consume.png",
        "fallback_etc": "res://assets/items/fallback_etc.png",
        "fallback_card": "res://assets/items/fallback_card.png",
    }


def build_paperdoll_index(paperdoll: dict[str, Any]) -> dict[int, dict[str, Any]]:
    idx: dict[int, dict[str, Any]] = {}
    for layer in ("hair", "face", "shirt", "bottom", "shoes", "weapon"):
        entries = paperdoll.get(layer, {})
        if not isinstance(entries, dict):
            continue
        for k, v in entries.items():
            if not str(k).isdigit() or not isinstance(v, dict):
                continue
            iid = int(k)
            idx[iid] = {
                "layer": layer,
                "id": iid,
                "tres": v.get("tres") or v.get("front_tres") or "",
            }
    return idx


def main() -> None:
    items_raw = {it["id"]: it for it in load_json(CANON_DATA / "items.json")["items"]}
    skills_raw = {s["id"]: s for s in load_json(CANON_DATA / "skills.json")["skills"]}
    npcs_raw = {n["id"]: n for n in load_json(CANON_DATA / "npcs.json")["npcs"]}
    shops_raw = {s["id"]: s for s in load_json(CANON_DATA / "shops.json")["shops"]}
    exclusions_doc = load_json(CANON_DATA / "anti_p2w_exclusions.json")
    excluded_ids: set[int] = set(exclusions_doc["items_classification"]["excluded_item_ids"])
    converted_fair_ids: set[int] = set(exclusions_doc["items_classification"].get("converted_to_fair_gameplay_ids", []))
    social_rules = load_json(CANON_DATA / "server_rules_social_infra.json")
    mb_catalog = social_rules.get("monster_book", {}).get("card_catalog", {})

    starter = load_json(WW_SHARED_DATA / "starter_items.json")
    tut_npcs = load_json(WW_SHARED_DATA / "npcs_tutorial.json")
    paperdoll = load_json(WW_SHARED_DATA / "paperdoll_catalog.json")
    paperdoll_index = build_paperdoll_index(paperdoll)

    # 1. Indexa Monster Book cards -> mob_id / transform_skill_id / boss flag
    card_meta: dict[int, dict[str, Any]] = {}
    for s in mb_catalog.get("normal_3card_sets", []):
        mob_id = s.get("mob_id_confirmed") or 0
        mob_name = MOB_NAMES_PTBR.get(mob_id, s.get("set_name", ""))
        tskill = int(s.get("transform_skill_id", 0))
        for ci in s.get("card_items", []):
            card_meta[int(ci["item_id"])] = {
                "mob_id": int(mob_id),
                "mob_name_ptbr": mob_name,
                "transform_skill_id": tskill,
                "is_boss": False,
                "slot": ci.get("slot", ""),
            }
    for bc in mb_catalog.get("boss_1card_items", []):
        card_meta[int(bc["item_id"])] = {
            "mob_id": int(bc.get("mob_id_confirmed") or 0),
            "mob_name_ptbr": bc.get("boss_name", ""),
            "transform_skill_id": int(bc.get("transform_skill_id", 0)),
            "is_boss": True,
            "slot": "BOSS",
        }

    # 2. Indexa menor preço de compra real nas lojas NPC
    shop_buy_prices: dict[int, int] = {}
    for sh in shops_raw.values():
        for si in sh.get("items", []):
            iid = int(si["item_id"])
            cost = int(si.get("cost", 0))
            if cost > 0 and (iid not in shop_buy_prices or cost < shop_buy_prices[iid]):
                shop_buy_prices[iid] = cost

    # 3. Coleta todos os itens canônicos relevantes (100% anti-P2W)
    selected_ids: set[int] = {ITEM_ID_ZED, 64, 67, 146, 188, 380, 381, 382, 383, 384, 385, 432, 436, 4413, 4414}

    # 3a. Itens iniciais (classes, armas, extras, cabelos, rostos, roupas)
    for cls in starter.get("classes", []):
        selected_ids.add(int(cls["starter_weapon_id"]))
        for ex in cls.get("starter_extras", []):
            selected_ids.add(int(ex["item_id"]))
        for g in ("male", "female"):
            selected_ids.update(int(x) for x in cls.get("hair_ids", {}).get(g, []))
            selected_ids.update(int(x) for x in cls.get("face_ids", {}).get(g, []))
    for gc in starter.get("clothing_by_gender", {}).values():
        for k in ("shirt_ids", "bottom_ids", "shoe_ids"):
            selected_ids.update(int(x) for x in gc.get(k, []))

    # 3b. Recompensas e objetivos de quests do tutorial
    for q in tut_npcs.get("quests", []):
        for it in q.get("rewards", {}).get("items", []):
            selected_ids.add(int(it["item_id"]))
        oid = int(q.get("objective", {}).get("item_id", 0))
        if oid > 0:
            selected_ids.add(oid)

    # 3c. Todos os itens das 7 lojas de Elgale
    for npc_id in ELGALE_SHOP_NPC_IDS:
        sh = shops_raw.get(npc_id)
        if sh:
            for si in sh.get("items", []):
                selected_ids.add(int(si["item_id"]))

    # 3d. Todos os 27 itens Monster_Card
    for iid, it in items_raw.items():
        if it["type"] == 100:
            selected_ids.add(iid)

    # 3e. Todos os drops dos mapas de Elgale (300..315)
    elgale_map_mobs: dict[int, set[int]] = {}  # mob_id -> set(map_id)
    for mid in range(300, 316):
        mp = CANON_DATA / "maps" / f"map_{mid}.json"
        if not mp.is_file():
            continue
        md = load_json(mp)
        for sp in md.get("spawns", []):
            sid = int(sp.get("mob_id") or sp.get("id") or 0)
            if sid <= 0:
                continue
            nd = npcs_raw.get(sid)
            if not nd:
                continue
            if int(nd.get("hp", 0)) > 0:
                elgale_map_mobs.setdefault(sid, set()).add(mid)
            for d in nd.get("drops", []):
                selected_ids.add(int(d["item_id"]))

    # 3f. Consumíveis clássicos, munições, pedras de encanto, mineração (ZERO Cash)
    for iid, it in items_raw.items():
        if iid in excluded_ids or it.get("is_cash"):
            continue
        if it["type"] in ALWAYS_INCLUDE_TYPES and it["type"] not in FORBIDDEN_TYPES:
            selected_ids.add(iid)

    # 4. Exporta assets base (Zed + fallbacks)
    special_assets = build_zed_assets()

    # 5. Constrói items_catalog.json + extrai ícones deduplicados
    catalog_items: list[dict[str, Any]] = []
    exported_icon_files: set[str] = {
        "zed_bag.png",
        "zed_coin_0.png",
        "zed_coin_1.png",
        "zed_coin_2.png",
        "zed_coin_3.png",
        "zed_coin_sheet.png",
        "fallback_equip.png",
        "fallback_consume.png",
        "fallback_etc.png",
        "fallback_card.png",
    }

    for iid in sorted(selected_ids):
        raw = items_raw.get(iid)
        if not raw:
            continue
        # Filtro anti-P2W estrito (ZERO itens Cash, rejeita excluded_ids e tipos proibidos)
        if iid in excluded_ids or raw.get("is_cash") or raw.get("type") in FORBIDDEN_TYPES:
            continue

        category = resolve_category(raw)
        equip_slot = resolve_equip_slot(raw, category)
        is_card = raw["type"] == 100
        cm = card_meta.get(iid, {})
        rarity = resolve_rarity(raw, category, bool(cm.get("is_boss", False)))

        # Cura / Buff via skills.json
        hp_restore = 0
        mp_restore = 0
        buff_dur = 0
        magic_id = int(raw.get("magic_id", 0))
        if magic_id > 0 and magic_id in skills_raw:
            ls = skills_raw[magic_id].get("level_scaling", {})
            hp_vals = ls.get("hp_recovery") or []
            mp_vals = ls.get("mp_recovery") or []
            dur_vals = ls.get("duration") or []
            if hp_vals:
                hp_restore = int(hp_vals[0])
            if mp_vals:
                mp_restore = int(mp_vals[0])
            if dur_vals:
                buff_dur = int(dur_vals[0])
        if hp_restore == 0 and category == "consume":
            hp_restore = int(raw.get("stats", {}).get("add_hp", 0))
        if mp_restore == 0 and category == "consume":
            mp_restore = int(raw.get("stats", {}).get("add_mp", 0))

        # Ícone 32x32 real (0 paths quebrados)
        if iid == ITEM_ID_ZED:
            icon_path = special_assets["zed_bag"]
        elif iid in EXISTING_STARTER_ICONS and (CLIENT_ITEMS_DIR / Path(EXISTING_STARTER_ICONS[iid]).name).is_file():
            icon_path = EXISTING_STARTER_ICONS[iid]
        else:
            tile_file = (raw.get("inventory_icon") or {}).get("tile_file")
            src_tile = find_tile_source(tile_file)
            if src_tile is not None:
                out_name = f"icon_{src_tile.name}"
                save_clean_icon(src_tile, CLIENT_ITEMS_DIR / out_name)
                exported_icon_files.add(out_name)
                icon_path = f"res://assets/items/{out_name}"
            else:
                fb_key = {
                    "equip": "fallback_equip",
                    "consume": "fallback_consume",
                    "card": "fallback_card",
                }.get(category, "fallback_etc")
                icon_path = special_assets[fb_key]

        # Garantia absoluta de integridade do path
        disk_icon = CLIENT_ITEMS_DIR / Path(icon_path).name
        assert disk_icon.is_file(), f"Ícone não encontrado em disco para item {iid}: {disk_icon}"

        # Sanitiza class_req (nunca Job4 >= 21)
        class_req = [int(c) for c in (raw.get("class_req") or []) if 0 < int(c) <= 20]

        max_stack = max(1, int(raw.get("max_stack", 1) or 1))
        name_ptbr = translate_name_ptbr(iid, raw.get("name", ""), raw["type"])
        desc_ptbr = translate_desc_ptbr(
            iid,
            raw.get("desc", ""),
            category,
            hp_restore,
            mp_restore,
            buff_dur,
            is_card,
            str(cm.get("mob_name_ptbr", "")),
        )
        sell_price = compute_sell_price(raw)
        buy_price = shop_buy_prices.get(iid, int(raw.get("price", 0)))

        raw_stats = raw.get("stats") or {}
        stats = {
            "min_attack": int(raw_stats.get("min_attack", 0)),
            "max_attack": int(raw_stats.get("max_attack", 0)),
            "physical_damage": int(raw_stats.get("physical_damage", 0)),
            "magic_atk": int(raw_stats.get("magic_atk", 0)),
            "def": int(raw_stats.get("def", 0)),
            "str": int(raw_stats.get("str", 0)),
            "dex": int(raw_stats.get("dex", 0)),
            "int": int(raw_stats.get("int", 0)),
            "vit": int(raw_stats.get("vit", 0)),
            "luk": int(raw_stats.get("luk", 0)),
            "add_hp": int(raw_stats.get("add_hp", 0)),
            "add_mp": int(raw_stats.get("add_mp", 0)),
            "hit_rate": int(raw_stats.get("hit_rate", 0)),
            "critical": int(raw_stats.get("critical", 0)),
            "speed": float(raw_stats.get("speed", 0.0)),
        }
        raw_elems = raw.get("elements") or {}
        elements = {
            "fire": int(raw_elems.get("fire", 0)),
            "water": int(raw_elems.get("water", 0)),
            "dark": int(raw_elems.get("dark", 0)),
            "holy": int(raw_elems.get("holy", 0)),
        }

        container_default = 0 if iid == ITEM_ID_ZED else (2 if category == "equip" else 3)

        entry = {
            "id": iid,
            "name_ptbr": name_ptbr,
            "name_en": raw.get("name", ""),
            "category": category,
            "container_default": container_default,
            "equip_slot": equip_slot,
            "slot_no": int(raw.get("slot_no", 0)),
            "slot_no2": int(raw.get("slot_no2", 0)),
            "type": int(raw["type"]),
            "type_name": raw.get("type_name", ""),
            "rarity": rarity,
            "level_req": int(raw.get("level_req", 0)),
            "class_req": class_req,
            "sex": int(raw.get("sex", 0)),
            "stats": stats,
            "elements": elements,
            "hp_restore": hp_restore,
            "mp_restore": mp_restore,
            "buff_duration_sec": buff_dur,
            "sell_price": sell_price,
            "buy_price": buy_price,
            "stackable": max_stack > 1,
            "max_stack": max_stack,
            "description_ptbr": desc_ptbr,
            "icon_path": icon_path,
            "paperdoll_part": paperdoll_index.get(iid),
            "is_zed": iid == ITEM_ID_ZED,
            "is_card": is_card,
            "monster_mob_id": int(cm.get("mob_id", 0)),
            "transform_skill_id": int(cm.get("transform_skill_id", 0)),
        }
        catalog_items.append(entry)

    catalog_by_id = {it["id"]: it for it in catalog_items}

    items_catalog_doc = {
        "schema_version": "1.0.0",
        "generated_at": datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
        "policy": {
            "anti_p2w": True,
            "zero_cash_items": True,
            "zero_fourth_job": True,
            "language": "pt-BR",
        },
        "zed_item_id": ITEM_ID_ZED,
        "special_assets": special_assets,
        "total_items": len(catalog_items),
        "items": catalog_items,
    }
    items_out_path = WW_SHARED_DATA / "items_catalog.json"
    items_out_path.write_text(json.dumps(items_catalog_doc, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")

    # 6. Constrói drop_tables.json para Elgale (Mapas 301..315) + cartas MonsterBook
    # Suplementos clássicos balanceados para mobs de Elgale (garantindo poções + cartas MonsterBook + equips iniciais)
    elgale_extra_drops: dict[int, list[dict[str, Any]]] = {
        21: [  # Yellow Puma (Mapas 302, 304) — mob confirmado do set Puma (4480/4481/4482)
            {"item_id": 380, "chance_pct": 30, "min_qty": 1, "max_qty": 2, "source": "elgale_classic_sustain"},
            {"item_id": 381, "chance_pct": 18, "min_qty": 1, "max_qty": 1, "source": "elgale_classic_sustain"},
            {"item_id": 4480, "chance_pct": 15, "min_qty": 1, "max_qty": 1, "source": "monster_book_rules"},
            {"item_id": 4481, "chance_pct": 10, "min_qty": 1, "max_qty": 1, "source": "monster_book_rules"},
            {"item_id": 4482, "chance_pct": 8, "min_qty": 1, "max_qty": 1, "source": "monster_book_rules"},
            {"item_id": 64, "chance_pct": 4, "min_qty": 1, "max_qty": 1, "source": "elgale_starter_gear"},
            {"item_id": 67, "chance_pct": 4, "min_qty": 1, "max_qty": 1, "source": "elgale_starter_gear"},
        ],
        74: [  # Leaf Puma (Mapas 304..306)
            {"item_id": 4197, "chance_pct": 35, "min_qty": 1, "max_qty": 1, "source": "elgale_classic_sustain"},
            {"item_id": 380, "chance_pct": 25, "min_qty": 1, "max_qty": 2, "source": "elgale_classic_sustain"},
            {"item_id": 381, "chance_pct": 20, "min_qty": 1, "max_qty": 1, "source": "elgale_classic_sustain"},
            {"item_id": 4480, "chance_pct": 12, "min_qty": 1, "max_qty": 1, "source": "monster_book_rules"},
            {"item_id": 4481, "chance_pct": 10, "min_qty": 1, "max_qty": 1, "source": "monster_book_rules"},
            {"item_id": 188, "chance_pct": 4, "min_qty": 1, "max_qty": 1, "source": "elgale_starter_gear"},
        ],
        63: [  # Blue Puma (Mapas 305..307)
            {"item_id": 380, "chance_pct": 25, "min_qty": 1, "max_qty": 2, "source": "elgale_classic_sustain"},
            {"item_id": 381, "chance_pct": 22, "min_qty": 1, "max_qty": 2, "source": "elgale_classic_sustain"},
            {"item_id": 4481, "chance_pct": 12, "min_qty": 1, "max_qty": 1, "source": "monster_book_rules"},
            {"item_id": 4482, "chance_pct": 10, "min_qty": 1, "max_qty": 1, "source": "monster_book_rules"},
            {"item_id": 146, "chance_pct": 4, "min_qty": 1, "max_qty": 1, "source": "elgale_starter_gear"},
        ],
        64: [  # Red Puma (Mapas 306..307)
            {"item_id": 383, "chance_pct": 20, "min_qty": 1, "max_qty": 1, "source": "elgale_classic_sustain"},
            {"item_id": 384, "chance_pct": 15, "min_qty": 1, "max_qty": 1, "source": "elgale_classic_sustain"},
            {"item_id": 4482, "chance_pct": 14, "min_qty": 1, "max_qty": 1, "source": "monster_book_rules"},
            {"item_id": 1284, "chance_pct": 3, "min_qty": 1, "max_qty": 1, "source": "elgale_classic_sustain"},
        ],
        521: [  # Wriggly (Mapa 307+)
            {"item_id": 380, "chance_pct": 25, "min_qty": 1, "max_qty": 2, "source": "elgale_classic_sustain"},
            {"item_id": 381, "chance_pct": 20, "min_qty": 1, "max_qty": 1, "source": "elgale_classic_sustain"},
        ],
        545: [  # Carrot Man (Mapa 307+)
            {"item_id": 383, "chance_pct": 22, "min_qty": 1, "max_qty": 1, "source": "elgale_classic_sustain"},
            {"item_id": 384, "chance_pct": 15, "min_qty": 1, "max_qty": 1, "source": "elgale_classic_sustain"},
        ],
    }

    drop_tables: list[dict[str, Any]] = []
    for mob_id in sorted(elgale_map_mobs.keys()):
        nd = npcs_raw.get(mob_id)
        if not nd:
            continue
        is_dummy = mob_id == 20
        money = nd.get("money") or {}
        zed_min = int(money.get("min", 0))
        zed_max = int(money.get("max", 0))
        canonical_zed_chance = int(money.get("drop_chance", 0))
        # No Mapa 302 (Yellow Puma 21), chance de Zed elevada para 75% (UX fluida e E2E confiável)
        effective_zed_chance = 0 if is_dummy else (75 if mob_id == 21 else max(canonical_zed_chance, 45 if zed_max > 0 else 0))

        seen_items: set[int] = set()
        drops_list: list[dict[str, Any]] = []

        # Primeiro drops canônicos de npcs.json (filtrando P2W)
        if not is_dummy:
            for d in nd.get("drops", []):
                iid = int(d.get("item_id", 0))
                if iid <= 0 or iid in excluded_ids or iid not in catalog_by_id or iid in seen_items:
                    continue
                seen_items.add(iid)
                cat_it = catalog_by_id[iid]
                qty = max(1, int(d.get("amount", 1)))
                drops_list.append({
                    "item_id": iid,
                    "name_ptbr": cat_it["name_ptbr"],
                    "category": cat_it["category"],
                    "chance_pct": int(d.get("chance", 0)),
                    "min_qty": qty,
                    "max_qty": qty,
                    "source": "canonical_npcs_json",
                })
            # Depois suplementos clássicos de Elgale + cartas Monster Book
            for ed in elgale_extra_drops.get(mob_id, []):
                iid = int(ed["item_id"])
                if iid in excluded_ids or iid not in catalog_by_id or iid in seen_items:
                    continue
                seen_items.add(iid)
                cat_it = catalog_by_id[iid]
                drops_list.append({
                    "item_id": iid,
                    "name_ptbr": cat_it["name_ptbr"],
                    "category": cat_it["category"],
                    "chance_pct": int(ed["chance_pct"]),
                    "min_qty": int(ed["min_qty"]),
                    "max_qty": int(ed["max_qty"]),
                    "source": ed["source"],
                })

        drop_tables.append({
            "mob_id": mob_id,
            "name_en": nd.get("name", ""),
            "name_ptbr": MOB_NAMES_PTBR.get(mob_id, nd.get("name", f"Monstro #{mob_id}")),
            "maps": sorted(elgale_map_mobs[mob_id]),
            "level": int(nd.get("level", 1)),
            "hp": int(nd.get("hp", 0)),
            "exp": int(nd.get("exp", 0)),
            "tutorial_dummy_no_drop": is_dummy,
            "zed": {
                "item_id": ITEM_ID_ZED,
                "min": zed_min,
                "max": zed_max,
                "chance_pct": effective_zed_chance,
                "canonical_chance_pct": canonical_zed_chance,
            },
            "drops": drops_list,
        })

    drop_tables_doc = {
        "schema_version": "1.0.0",
        "generated_at": datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
        "policy": {
            "anti_p2w": True,
            "ttro_seconds": 30,
            "ttl_seconds": 90,
            "pickup_max_dist_px": 160,
            "zed_item_id": ITEM_ID_ZED,
            "scarecrow_20_suppressed": True,
        },
        "total_mobs": len(drop_tables),
        "mobs": drop_tables,
    }
    drops_out_path = WW_SHARED_DATA / "drop_tables.json"
    drops_out_path.write_text(json.dumps(drop_tables_doc, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")

    # Resumo de verificação
    by_cat: dict[str, int] = {}
    for it in catalog_items:
        by_cat[it["category"]] = by_cat.get(it["category"], 0) + 1
    png_count = len(list(CLIENT_ITEMS_DIR.glob("*.png")))
    print(f"[export_items_drops] items_catalog.json: {len(catalog_items)} itens ({by_cat})")
    print(f"[export_items_drops] drop_tables.json: {len(drop_tables)} mobs de Elgale")
    print(f"[export_items_drops] assets/items/: {png_count} PNGs + zed_coin_anim.tres (0 paths quebrados)")


if __name__ == "__main__":
    main()
