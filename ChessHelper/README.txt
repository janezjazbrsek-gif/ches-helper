CHESS HELPER  (for games against bots)
======================================

Shows Stockfish's best move for White AND for Black for any chess board
visible on your screen (chess.com, Lichess, or any other 2D board).

FIRST TIME
1. Unzip this whole folder somewhere (e.g. Documents). Keep stockfish.exe
   next to ChessHelper.exe.
2. Double-click ChessHelper.exe. (If Windows SmartScreen warns you, click
   "More info" -> "Run anyway". It's unsigned, that's all.)
3. Open a game vs a bot so the board shows the STARTING position.
4. The app finds the board by itself. Click "Learn pieces" once.
   It remembers this piece style, so next time you don't need to do this.
   (Using a different site or piece set? Click "Learn pieces" again at the
   start of a game on that site - it keeps up to 8 styles.)

WHILE PLAYING
- Green arrow  = best move if it's White's turn
- Blue arrow   = best move if it's Black's turn
- Arrows are shown in the app and drawn on top of the real board
  ("Screen arrows" button turns that off).
- The numbers are the evaluation for the side to move (+1.00 = about a
  pawn better, "Mate in 3" = forced mate).

BUTTONS
- Find board    : search the screen again (e.g. after moving the window)
- Select board  : drag a box around the board yourself if it isn't found
- Learn pieces  : teach it the pieces (board must be in starting position)
- Flip board    : if it guesses the board's orientation wrong
- Pause         : stop watching the screen

TIPS
- The whole board must be visible and not covered by other windows.
- Keep the browser zoom the same as when you clicked "Learn pieces"
  for best results (it usually copes with zoom changes anyway).

Stockfish is free software (GPLv3) by the Stockfish developers:
https://stockfishchess.org  - see Copying.txt.
