# code

Code patterns: compiles a snippet with `$X` and `$$$A` placeholders in one of eleven languages, matches it against parsed files through treescan, and proves whether two patterns clash or coexist from each grammar's model.
grammars/ holds only generated files, written by TestGeneratedLanguagesMatchTheirGrammars: per language, the grammar model, its reach table and the hookup to the grammar's Go binding that loads its parser.

It leaves out parsing itself, which treescan does, and claim ops, which src/engine/text adds.
