# Como publicar uma versão

O programa procura versões novas nas [releases do projeto](https://github.com/juliocesar-jc/re-nascido/releases) e **só oferece versões finais**. Ele ignora sozinho os rascunhos, tudo o que está marcado como pré-lançamento e qualquer tag que não seja só número, como `v1.0.1-rc1` ou `v1.0.1-beta`.

A tag é o nome da versão no GitHub. Os exemplos abaixo usam a 1.0.1.

## Antes: juntar um PR na main

O botão **Merge** do GitHub grava o nome e o e-mail da conta no projeto. Por isso ele fica bloqueado, e quem junta é um robô:

1. Abra o PR e espere o teste **montar** ficar verde (o robô também espera, por até 25 minutos).
2. Escreva um comentário no PR só com `/juntar`.
3. Em um ou dois minutos o PR aparece como juntado. Se algo impedir, o robô escreve o motivo no próprio PR. Acerte e comente `/juntar` de novo.

Também dá para usar **Actions > Juntar PR > Run workflow**, com o número do PR. Só o dono do repositório consegue. O robô é o `.github/workflows/juntar.yml`.

Editar arquivos pelo site do GitHub também grava o nome da conta. O robô junta um PR assim como um commit só, sem o nome, mas os commits originais continuam visíveis na página do PR.

## Avisos de atualização e de falhas (Dependabot)

O GitHub confere sozinho as bibliotecas e as ações que o projeto usa (`.github/dependabot.yml`):

- **Falha de segurança (CVE):** aparece na aba **Security**, chega por e-mail, conforme os seus avisos do GitHub, e o Dependabot abre um PR com a correção.
- **Versão nova:** toda segunda-feira ele abre um PR para o que mudou.

Nos dois casos, espere o teste **montar** ficar verde e comente `/juntar`. A correção só chega aos jogadores na próxima versão publicada.

O Dependabot não troca a versão do Go. Ela está escrita em `montar.yml`, `assinar.yml`, `montar-tudo.ps1` e `README.md`.

## 1. Montar o arquivo

O `RE-NASCIDO.exe` é montado pelo `montar-tudo.ps1`, que roda os testes, compila, grava o número da versão no arquivo e, se o antivírus do Windows estiver ligado, passa o arquivo por ele. No GitHub:

1. Junte as mudanças na `main`, comentando `/juntar` no PR.
2. Abra **Actions > Montar e assinar a versão** (`assinar.yml`) e clique em **Run workflow**, na `main`. Em "Versão a montar", escreva a tag, como `v1.0.1`.
3. Quando terminar, baixe o arquivo no fim da página dessa execução. Ele vem dentro de um `.zip`:
   - `RE-NASCIDO-assinado`, quando a assinatura digital estiver configurada (ela precisa ser aprovada à mão no SignPath);
   - `RE-NASCIDO-sem-assinatura`, enquanto não estiver.

Use só o arquivo montado para aquela tag. O arquivo de um teste (`v1.0.1-rc1`) se apresenta como teste: para a versão final, monte de novo com `v1.0.1`.

## 2a. Publicar uma versão de teste

1. Abra **Releases > Draft a new release**.
2. Crie a tag `v1.0.1-rc1`, apontando para a `main`.
3. Anexe o arquivo, com o nome `RE-NASCIDO.exe`.
4. Marque **Set as a pre-release**.
5. **Nunca** marque **Set as the latest release**.
6. Clique em **Publish release**.

Quem vai testar baixa o arquivo pela página da release. O programa não avisa ninguém.

## 2b. Publicar uma versão final

1. Abra **Releases > Draft a new release**.
2. Crie a tag `v1.0.1`, sem nada depois do número, apontando para a `main`.
3. Anexe o arquivo, com o nome exato `RE-NASCIDO.exe`. Só um arquivo com esse nome.
4. Deixe **Set as a pre-release** desmarcado.
5. Clique em **Save draft**. Ninguém recebe um rascunho.
6. Confira a lista abaixo.
7. Abra o rascunho e clique em **Publish release**. A partir daí o programa oferece a versão.

## O que conferir antes de publicar

- O número é maior que o da última versão publicada.
- A tag está certa: `v1.0.1`, com o `v` e três números.
- O arquivo se chama `RE-NASCIDO.exe` e, em Propriedades > Detalhes, mostra a versão `1.0.1.1000`.
- O arquivo foi testado: abre, prepara o jogo e uma partida funciona.
- O `CHANGELOG.md` conta o que mudou.
- O link de download do `README.md` aponta para a versão nova (troque depois de publicar).

Depois de publicar, abra **Actions > Conferir a versão publicada**. Se estiver vermelho, clique para ler o que acertar. Esse aviso só confere a marcação e o nome do arquivo, e não impede a publicação.

## Se saiu uma versão com defeito

1. Para ninguém mais receber, abra a release e apague-a, ou marque **Set as a pre-release**. O aviso de conferência vai ficar vermelho nesse caso, e é esperado.
2. Conserte e publique com um número **maior**, como `v1.0.2`.

O programa nunca volta para uma versão anterior. Quem já atualizou só sai da versão com defeito quando houver um número maior. Não troque o arquivo de uma versão já publicada: publique outra.
