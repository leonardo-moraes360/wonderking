@anti-p2w
Feature: 07 - Conformidade Estrita Anti-P2W e Anti-Idle

  @onda1
  Scenario: Itens e opcodes P2W excluidos sao bloqueados no loader e em drops no chao
    Given um servidor Wonder World em execucao
    And o cliente "gm" entrou no mapa 300 como "AntiP2WGM" usando conta "wk3r" classe 1
    Then o GameData reconhece como excluidos os itens P2W:
      | item_id |
      | 4357    |
      | 5457    |
      | 4479    |
      | 3702    |
      | 842     |
      | 5141    |
      | 5142    |
      | 5143    |
      | 5768    |
    And tentar spawnar drop no mapa 300 para qualquer um desses itens P2W falha com ErrExcludedP2WItem
    And o GameData reconhece como vetados os opcodes P2W e KR WK3:
      | opcode |
      | 255    |
      | 270    |
      | 353    |
      | 424    |
      | 433    |
      | 500    |
      | 722    |

  @onda1
  Scenario: Container 4 (Cash) e rejeitado pela constraint CHECK do SQLite WAL
    Given um servidor Wonder World em execucao
    And o cliente "heroi" entrou no mapa 300 como "NoCashBag" usando conta "dummy" classe 1
    Then tentar persistir um item no container 4 (Cash) para "heroi" falha no SQLite WAL
    And persistir um item no container 3 (Etc) para "heroi" tem sucesso

  @onda1
  Scenario: Criacao de personagem com Job4 (21..28) e bloqueada pelo servidor
    Given um servidor Wonder World em execucao
    And o cliente "heroi" esta autenticado no lobby como "dummy" no canal 1 do mundo 1
    Then o GameData marca como excluidos os jobs de Job4:
      | job_id |
      | 21     |
      | 24     |
      | 28     |
    When o cliente "heroi" tenta criar personagem "BadJob4A" no slot 0 com classe 21
    Then a criacao de personagem de "heroi" e rejeitada
    When o cliente "heroi" tenta criar personagem "BadJob4B" no slot 0 com classe 28
    Then a criacao de personagem de "heroi" e rejeitada

  @onda1
  Scenario: Acesso ao mapa excluido 999 (Item Mall) e bloqueado
    Given um servidor Wonder World em execucao
    And o cliente "heroi" entrou no mapa 300 como "NoItemMall" usando conta "dummy" classe 1
    Then o GameData marca o mapa 999 como excluido
    When o cliente "heroi" tenta mudar para o mapa 999
    Then a mudanca de mapa de "heroi" e rejeitada e o personagem permanece no mapa 300

  @onda1
  Scenario: Cosmeticos no Wardrobe (container 1) ou com IsCosmetic=true concedem zero stats de combate
    Given o calculo canonico de stats derivados para Swordsman nivel 10
    When comparo stats sem equipamentos contra stats com itens cosmeticos ou no Wardrobe carregando +500 DEF e +50 STR
    Then todos os stats derivados de combate permanecem identicos com diferenca zero

  @onda2
  Scenario: Lojas NPC, recompensas de quest e caixas Event_Gift sanitizadas nunca entregam itens P2W excluidos
    Given um servidor Wonder World em execucao
    And as lojas NPC e as caixas Event_Gift sanitizadas 5026, 5027 e 5028 estao carregadas
    Then nenhuma loja NPC lista item presente em anti_p2w_exclusions.json
    And abrir as caixas 5026, 5027 e 5028 nunca sorteia itens excluidos como 4352 ou 3702
    And abrir caixas contaminadas excluidas (842, 5141, 5142, 5143, 5768) e rejeitado

  @onda2
  Scenario: Job Change via protocolo WebSocket bloqueia tier >= 3 e qualquer job_id de Job4 (21..28)
    Given um servidor Wonder World em execucao
    And o cliente "veterano" possui um personagem Job3 nivel 100
    When o cliente "veterano" envia job.change solicitando Job4 (job_id 21)
    Then o servidor rejeita a mudanca de classe por violacao da politica anti-P2W
