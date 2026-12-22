@onda2 @inventory @shop @warper
Feature: 03 - Inventario, Equipamentos, Lojas NPC e Warper Wapi

  Scenario: Equipar item valida slotNo, slotNo2, classe, genero e nivel minimo
    Given um servidor Wonder World em execucao
    And o cliente "heroi" entrou no mapa 300 como "EquipTester" usando conta "dummy" classe 1
    And o inventario Equip de "heroi" contem uma arma de Mago nivel 10 no slot 0
    When o cliente "heroi" envia inventory.equip do slot 0 para o slot de arma 3
    Then o servidor rejeita o equipamento por requisito de classe e nivel
    And o slot de arma 3 de "heroi" permanece inalterado

  Scenario: Desequipar item move de Equipped para container Equip sem sobrescrever slot ocupado
    Given um servidor Wonder World em execucao
    And o cliente "heroi" entrou no mapa 300 como "UnequipHero" usando conta "dummy" classe 1
    When o cliente "heroi" envia inventory.unequip do slot equipado 3 para o primeiro slot livre de Equip
    Then o servidor move o item para o container Equip e emite inventory.update
    And os stats derivados de "heroi" sao recalculados sem o bonus da arma

  Scenario: Mover e empilhar itens em Etc aplica merge atomico respeitando max_stack normalizado
    Given um servidor Wonder World em execucao
    And o cliente "heroi" entrou no mapa 300 como "StackHero" usando conta "dummy" classe 1
    And o container Etc de "heroi" possui item 380 quantidade 5 no slot 0 e item 380 quantidade 7 no slot 1
    When o cliente "heroi" envia inventory.move do slot 1 para o slot 0 no container Etc
    Then o slot 0 do container Etc contem item 380 quantidade 12 e o slot 1 fica vazio

  Scenario: Equipar cosmetico no Wardrobe nao altera stats de combate
    Given um servidor Wonder World em execucao
    And o cliente "heroi" entrou no mapa 300 como "WardrobeHero" usando conta "dummy" classe 1
    And o inventario de "heroi" contem um item cosmetico convertido sem stats de combate
    When o cliente "heroi" equipa o item cosmetico no container Wardrobe 1
    Then os stats derivados de combate de "heroi" permanecem identicos ao baseline

  Scenario: Coleta de drop via protocolo WebSocket credita Zed para o item 435
    Given um servidor Wonder World em execucao
    And o cliente "heroi" entrou no mapa 300 como "LootProto" usando conta "dummy" classe 1
    And existe um drop no chao do item 435 (Zed) quantidade 250 proximo a "heroi"
    When o cliente "heroi" envia drop.pickup para esse drop
    Then o saldo Zed de "heroi" aumenta em 250
    And todos no mapa recebem drop.disappear para o drop coletado

  Scenario: Compra em loja NPC aplica preco autoritativo de shops.json em transacao ACID
    Given um servidor Wonder World em execucao
    And o cliente "heroi" esta no mapa de um mercador NPC valido com 1000 Zed
    When o cliente "heroi" envia shop.buy para um item valido do mercador dentro do saldo
    Then o saldo Zed de "heroi" e debitado pelo custo de shops.json e o item entra no inventario
    When o cliente "heroi" tenta shop.buy com saldo Zed insuficiente
    Then a compra e rejeitada atomicamente sem debitar Zed nem adicionar itens

  Scenario: Venda em loja NPC aplica formula canonica e impede venda duplicada do mesmo slot
    Given um servidor Wonder World em execucao
    And o cliente "heroi" esta no mapa de um mercador NPC valido com 2 unidades do item Etc 380 no slot 0
    When o cliente "heroi" envia shop.sell de 2 unidades do slot 0
    Then o saldo Zed de "heroi" aumenta em 40 Zed e o slot 0 e removido
    When o cliente "heroi" tenta vender novamente o mesmo slot 0
    Then o servidor rejeita a venda sem creditar Zed adicional

  Scenario: Warper Wapi valida presenca do NPC no mapa, rota autoritativa e saldo Zed
    Given um servidor Wonder World em execucao
    And o cliente "heroi" esta no mapa 303 (Elgaill Town) com 600 Zed
    When o cliente "heroi" tenta shop.buy no NPC Warper 442 (Wapi)
    Then o servidor rejeita a compra porque 442 e um NPC Warper e nao mercador
    When o cliente "heroi" envia warper.use no NPC 442 rota 0 ignorando map_id arbitrario do cliente
    Then o servidor debita 500 Zed e teleporta "heroi" para o mapa 316 (Dioraf Bridge)
    When o cliente "heroi" tenta warper.use com saldo Zed insuficiente
    Then o servidor rejeita o teleporte sem debitar Zed
