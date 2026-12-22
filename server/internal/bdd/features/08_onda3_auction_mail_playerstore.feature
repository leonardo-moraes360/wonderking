@onda3 @economy @auction @mail @playerstore
Feature: 08 - Onda 3: Auction House (7%), Mail Offline ACID e PlayerStore (Mapa 994)

  @auction
  Scenario: Auction House cria anuncio, lista paginado e executa compra ACID com taxa exata de 7%
    Given um servidor Wonder World em execucao
    And os clientes "vendedor" e "comprador" estao online com item valido e 2000 Zed
    When "vendedor" anuncia o item via auction.create por 1000 Zed com duracao de 72 horas
    Then o item e movido para escrow da Auction House e aparece na consulta paginada auction.list
    When "comprador" compra o anuncio via auction.buy
    Then "comprador" paga exatamente 1000 Zed e recebe o item em transacao SQL ACID
    And "vendedor" recebe exatamente 930 Zed apos a taxa canonica de 7% (70 Zed retidos)
    And o anuncio deixa de aparecer como ativo em auction.list

  @auction @concurrency
  Scenario: Auction House garante anti-race em compras simultaneas com zero dupe
    Given um servidor Wonder World em execucao
    And o cliente "vendedor" anunciou um item unico na Auction House por 500 Zed
    And os clientes "compA" e "compB" possuem 1000 Zed cada
    When "compA" e "compB" enviam auction.buy simultaneamente para o mesmo anuncio
    Then exatamente um comprador conclui a compra e recebe o item unico com zero dupe
    And o outro comprador recebe erro de anuncio indisponivel mantendo intactos seus 1000 Zed

  @auction
  Scenario: Auction House permite cancelamento pelo vendedor e rejeita cancelamento ou autocompra indevidos
    Given um servidor Wonder World em execucao
    And o cliente "vendedor" anunciou um item na Auction House por 800 Zed e "intruso" esta online com 2000 Zed
    When "intruso" tenta cancelar o anuncio de "vendedor" via auction.cancel
    Then o servidor rejeita o cancelamento por falta de posse e o anuncio permanece ativo
    When "vendedor" tenta comprar o proprio anuncio via auction.buy
    Then o servidor rejeita a autocompra sem alterar Zed nem o anuncio
    When "vendedor" envia auction.cancel para seu anuncio
    Then o anuncio e encerrado e o item retorna integralmente ao inventario de "vendedor"

  @auction
  Scenario: Auction House devolve item ao vendedor quando o anuncio expira
    Given um servidor Wonder World em execucao
    And o cliente "vendedor" anunciou um item na Auction House com expiracao configurada
    When o prazo do anuncio expira e o ciclo de expiracao e executado
    Then o anuncio muda para estado expirado e deixa de aceitar compras em auction.buy
    And o item retorna integralmente ao inventario ou caixa de devolucao de "vendedor"

  @mail
  Scenario: Mail entrega mensagem offline com anexo de Zed e item e garante claim ACID unico
    Given um servidor Wonder World em execucao
    And o personagem "DestOffline" existe persistido no SQLite WAL e esta desconectado
    And o cliente "remetente" esta online com 1500 Zed e um item valido no inventario
    When "remetente" envia mail.send para "DestOffline" anexando 500 Zed e o item
    Then 500 Zed e o item sao debitados atomicamente de "remetente" e persistidos em mail_messages
    When "DestOffline" conecta, consulta mail.list e abre a mensagem via mail.read
    Then a mensagem offline exibe o anexo pendente de 500 Zed e o item
    When "DestOffline" envia mail.claim para a mensagem
    Then "DestOffline" recebe 500 Zed e o item atomicamente uma unica vez
    When "DestOffline" envia um segundo mail.claim para a mesma mensagem
    Then o servidor rejeita o segundo resgate impedindo qualquer duplicacao de Zed ou item

  @mail
  Scenario: Mail recusa exclusao com anexo nao resgatado e permite exclusao apos claim
    Given um servidor Wonder World em execucao
    And o cliente "destinatario" possui uma mensagem de mail com anexo de 200 Zed ainda nao resgatado
    When "destinatario" tenta excluir a mensagem via mail.delete
    Then o servidor rejeita a exclusao preservando a mensagem e o anexo intactos
    When "destinatario" resgata o anexo via mail.claim e depois envia mail.delete
    Then a mensagem e excluida com sucesso e desaparece de mail.list

  @playerstore
  Scenario: PlayerStore exige mapa 994, aplica escrow real por ItemInstance UID e compra ACID com taxa 0%
    Given um servidor Wonder World em execucao
    And o cliente "lojista" esta no mapa 300 com um item valido no inventario
    When "lojista" tenta abrir loja via pstore.open no mapa 300
    Then o servidor rejeita a abertura pois PlayerStore e restrito ao mapa 994 (Open Market)
    When "lojista" entra no mapa 994 e abre loja via pstore.open listando o item por 600 Zed
    Then a loja fica visivel em pstore.list e pstore.view com escrow ativo no UID do item
    And "lojista" e impedido de dropar ou vender em NPC o item bloqueado em escrow da loja
    When o cliente "comprador" entra no mapa 994 com 1000 Zed e compra via pstore.buy
    Then "comprador" paga 600 Zed e recebe o item em transacao SQL ACID
    And "lojista" recebe exatamente 600 Zed integrais com taxa de 0%

  @playerstore
  Scenario: PlayerStore fecha automaticamente e libera escrow no disconnect ou troca de mapa
    Given um servidor Wonder World em execucao
    And o cliente "lojistaA" abriu uma PlayerStore no mapa 994 com um item em escrow
    When "lojistaA" muda para o mapa 303 saindo de Open Market
    Then a PlayerStore de "lojistaA" e fechada automaticamente e o item volta livre ao inventario
    And o cliente "lojistaB" abriu uma PlayerStore no mapa 994 com um item em escrow
    When "lojistaB" desconecta abruptamente
    Then a PlayerStore de "lojistaB" desaparece de pstore.list e o item em escrow e devolvido sem perda
