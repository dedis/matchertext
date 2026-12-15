![xml]
html{xmlns=[http://www.w3.org/1999/xhtml] lang=[en]}[
head[
  meta{charset=[UTF-8]}[]
  title[Degree-2 Quadratic Functions and How to Solve Them]
]
body[
  h1[Degree-2 Quadratic Functions]

  section[
    h2[1. Standard Form]
    p[A degree-2 (quadratic) function has the form:]
    math{xmlns=[http://www.w3.org/1998/Math/MathML] display=[block]}[
      mrow[
        mi[f]
        mo[[(<)]]mi[x]mo[[(>)]]
        mo[=]
        mi[a]msup[mi[x]mn[2]] 
        mo[+]
        mi[b]mi[x]
        mo[+]
        mi[c]
        mo[,]
        mspace{width=[1em]}[]
        mi[a]mo[≠]mn[0]
      ]
    ]
    p[Solving the quadratic equation means finding all roots where
      math{xmlns=[http://www.w3.org/1998/Math/MathML]}[
        mrow[
          mi[a]msup[mi[x]mn[2]]
          mo[+]mi[b]mi[x]
          mo[+]mi[c]
          mo[=]mn[0]
        ]
      ].
    ]
  ]

  section[
    h2[2. Vertex Form and Symmetry]
    p[Completing the square rewrites the parabola around its vertex
      math{xmlns=[http://www.w3.org/1998/Math/MathML]}[
        mrow[mo[[(<)]]mi[h]mo[,]mi[k]mo[[(>)]]]
      ]:
    ]
    math{xmlns=[http://www.w3.org/1998/Math/MathML] display=[block]}[
      mrow[
        mi[f]mo[[(<)]]mi[x]mo[[(>)]]
        mo[=]
        mi[a]
        msup[
          mrow[mo[[(<)]]mi[x]mo[−]mi[h]mo[[(>)]]]
          mn[2]
        ]
        mo[+]mi[k]
        mo[,]
        mspace{width=[1em]}[]
        mi[h]mo[=]
        mo[−]
        mfrac[mi[b]mrow[mn[2]mi[a]]]
        mo[,]
        mspace{width=[1em]}[]
        mi[k]mo[=]
        mi[c]mo[−]
        mfrac[
          msup[mi[b]mn[2]]
          mrow[mn[4]mi[a]]
        ]
      ]
    ]
  ]

  section[
    h2[3. Derivation by Completing the Square]
    math{xmlns=[http://www.w3.org/1998/Math/MathML] display=[block]}[
      mtable{columnalign=[right center left] rowspacing=[0.6em]}[
        mtr[
          mtd[
            mrow[
              mi[a]msup[mi[x]mn[2]]
              mo[+]mi[b]mi[x]
              mo[+]mi[c]
            ]
          ]
          mtd[mo[=]]
          mtd[mn[0]]
        ]
        mtr[
          mtd[
            mrow[
              msup[mi[x]mn[2]]
              mo[+]
              mfrac[mi[b]mi[a]]mi[x]
            ]
          ]
          mtd[mo[=]]
          mtd[
            mrow[mo[−]mfrac[mi[c]mi[a]]]
          ]
        ]
        mtr[
          mtd[
            mrow[
              msup[mi[x]mn[2]]
              mo[+]
              mfrac[mi[b]mi[a]]mi[x]
              mo[+]
              msup[
                mrow[
                  mo[[(<)]]
                  mfrac[mi[b]mrow[mn[2]mi[a]]]
                  mo[[(>)]]
                ]
                mn[2]
              ]
            ]
          ]
          mtd[mo[=]]
          mtd[
            mrow[
              mfrac[
                msup[mi[b]mn[2]]
                mrow[mn[4]msup[mi[a]mn[2]]]
              ]
              mo[−]
              mfrac[mi[c]mi[a]]
            ]
          ]
        ]
        mtr[
          mtd[
            msup[
              mrow[
                mo[[(<)]]
                mi[x]mo[+]
                mfrac[mi[b]mrow[mn[2]mi[a]]]
                mo[[(>)]]
              ]
              mn[2]
            ]
          ]
          mtd[mo[=]]
          mtd[
            mfrac[
              mrow[
                msup[mi[b]mn[2]]
                mo[−]
                mn[4]mi[a]mi[c]
              ]
              mrow[mn[4]msup[mi[a]mn[2]]]
            ]
          ]
        ]
        mtr[
          mtd[
            mrow[
              mi[x]mo[+]
              mfrac[mi[b]mrow[mn[2]mi[a]]]
            ]
          ]
          mtd[mo[=]]
          mtd[
            mrow[
              mo[±]
              mfrac[
                msqrt[
                  mrow[
                    msup[mi[b]mn[2]]
                    mo[−]
                    mn[4]mi[a]mi[c]
                  ]
                ]
                mrow[mn[2]mi[a]]
              ]
            ]
          ]
        ]
        mtr[
          mtd[mi[x]]
          mtd[mo[=]]
          mtd[
            mfrac[
              mrow[
                mo[−]mi[b]mo[±]
                msqrt[
                  mrow[
                    msup[mi[b]mn[2]]
                    mo[−]
                    mn[4]mi[a]mi[c]
                  ]
                ]
              ]
              mrow[mn[2]mi[a]]
            ]
          ]
        ]
      ]
    ]
  ]

  section[
    h2[4. The Discriminant and Root Classification]
    p[Define the discriminant
      math{xmlns=[http://www.w3.org/1998/Math/MathML]}[
        mrow[
          mi[Δ]mo[=]
          msup[mi[b]mn[2]]
          mo[−]
          mn[4]mi[a]mi[c]
        ]
      ].
      The sign of math{xmlns=[http://www.w3.org/1998/Math/MathML]}[mi[Δ]] determines the roots:
    ]
    math{xmlns=[http://www.w3.org/1998/Math/MathML] display=[block]}[
      mrow[
        mi[x]mo[=]
        mo[[{>}]]
        mtable{columnalign=[left left] columnspacing=[1.5em] rowspacing=[0.6em]}[
          mtr[
            mtd[
              mrow[
                mfrac[
                  mrow[mo[−]mi[b]mo[+]msqrt[mi[Δ]]]
                  mrow[mn[2]mi[a]]
                ]
                mo[,]
                mspace{width=[0.5em]}[]
                mfrac[
                  mrow[mo[−]mi[b]mo[−]msqrt[mi[Δ]]]
                  mrow[mn[2]mi[a]]
                ]
              ]
            ]
            mtd[
              mrow[mtext[if ]mi[Δ]mo[[gt]]mn[0]mtext[ (two distinct real roots)]]
            ]
          ]
          mtr[
            mtd[
              mrow[mo[−]mfrac[mi[b]mrow[mn[2]mi[a]]]]
            ]
            mtd[
              mrow[mtext[if ]mi[Δ]mo[=]mn[0]mtext[ (one double real root)]]
            ]
          ]
          mtr[
            mtd[
              mrow[
                mo[−]mfrac[mi[b]mrow[mn[2]mi[a]]]
                mo[±]
                mfrac[
                  msqrt[mrow[mo[−]mi[Δ]]]
                  mrow[mn[2]mi[a]]
                ]
                mi[i]
              ]
            ]
            mtd[
              mrow[mtext[if ]mi[Δ]mo[<]mn[0]mtext[ (two complex conjugate roots)]]
            ]
          ]
        ]
      ]
    ]
  ]

  section[
    h2[5. Vieta's Formulas and Factored Form]
    p[If math{xmlns=[http://www.w3.org/1998/Math/MathML]}[msub[mi[r]mn[1]]] and
      math{xmlns=[http://www.w3.org/1998/Math/MathML]}[msub[mi[r]mn[2]]] are the roots, then:]
    math{xmlns=[http://www.w3.org/1998/Math/MathML] display=[block]}[
      mtable{columnalign=[left] rowspacing=[0.6em]}[
        mtr[
          mtd[
            mrow[
              mi[a]msup[mi[x]mn[2]]
              mo[+]mi[b]mi[x]
              mo[+]mi[c]
              mo[=]
              mi[a]
              mo[[(<)]]mi[x]mo[−]msub[mi[r]mn[1]]mo[[(>)]]
              mo[[(<)]]mi[x]mo[−]msub[mi[r]mn[2]]mo[[(>)]]
            ]
          ]
        ]
        mtr[
          mtd[
            mrow[
              msub[mi[r]mn[1]]mo[+]msub[mi[r]mn[2]]
              mo[=]
              mo[−]mfrac[mi[b]mi[a]]
              mo[,]
              mspace{width=[1.5em]}[]
              msub[mi[r]mn[1]]msub[mi[r]mn[2]]
              mo[=]
              mfrac[mi[c]mi[a]]
            ]
          ]
        ]
      ]
    ]
  ]

  section[
    h2[6. Worked Examples]

    h3[Example A: Two Real Roots (Δ > 0)]
    p[Solve math{xmlns=[http://www.w3.org/1998/Math/MathML]}[
      mrow[mn[2]msup[mi[x]mn[2]]mo[−]mn[5]mi[x]mo[+]mn[2]mo[=]mn[0]]
    ]:]
    math{xmlns=[http://www.w3.org/1998/Math/MathML] display=[block]}[
      mtable{columnalign=[right center left] rowspacing=[0.5em]}[
        mtr[
          mtd[mi[Δ]]
          mtd[mo[=]]
          mtd[
            mrow[
              msup[mrow[mo[[(<)]]mo[−]mn[5]mo[[(>)]]]mn[2]]
              mo[−]mn[4]mo[[(<)]]mn[2]mo[[(>)]]mo[[(<)]]mn[2]mo[[(>)]]
              mo[=]mn[25]mo[−]mn[16]mo[=]mn[9]
            ]
          ]
        ]
        mtr[
          mtd[mi[x]]
          mtd[mo[=]]
          mtd[
            mrow[
              mfrac[mrow[mn[5]mo[±]msqrt[mn[9]]]mn[4]]
              mo[=]
              mfrac[mrow[mn[5]mo[±]mn[3]]mn[4]]
              mo[⇒]
              msub[mi[x]mn[1]]mo[=]mn[2]
              mo[,]mspace{width=[0.8em]}[]
              msub[mi[x]mn[2]]mo[=]mfrac[mn[1]mn[2]]
            ]
          ]
        ]
      ]
    ]

    h3[Example B: Double Real Root (Δ = 0)]
    p[Solve math{xmlns=[http://www.w3.org/1998/Math/MathML]}[
      mrow[msup[mi[x]mn[2]]mo[−]mn[6]mi[x]mo[+]mn[9]mo[=]mn[0]]
    ]:]
    math{xmlns=[http://www.w3.org/1998/Math/MathML] display=[block]}[
      mtable{columnalign=[right center left] rowspacing=[0.5em]}[
        mtr[
          mtd[mi[Δ]]
          mtd[mo[=]]
          mtd[
            mrow[
              msup[mrow[mo[[(<)]]mo[−]mn[6]mo[[(>)]]]mn[2]]
              mo[−]mn[4]mo[[(<)]]mn[1]mo[[(>)]]mo[[(<)]]mn[9]mo[[(>)]]
              mo[=]mn[36]mo[−]mn[36]mo[=]mn[0]
            ]
          ]
        ]
        mtr[
          mtd[mrow[msup[mrow[mo[[(<)]]mi[x]mo[−]mn[3]mo[[(>)]]]mn[2]]]]
          mtd[mo[=]]
          mtd[mrow[mn[0]mo[⇒]mi[x]mo[=]mn[3]]]
        ]
      ]
    ]

    h3[Example C: Complex Conjugate Roots (Δ < 0)]
    p[Solve math{xmlns=[http://www.w3.org/1998/Math/MathML]}[
      mrow[msup[mi[x]mn[2]]mo[+]mn[2]mi[x]mo[+]mn[5]mo[=]mn[0]]
    ]:]
    math{xmlns=[http://www.w3.org/1998/Math/MathML] display=[block]}[
      mtable{columnalign=[right center left] rowspacing=[0.5em]}[
        mtr[
          mtd[mi[Δ]]
          mtd[mo[=]]
          mtd[
            mrow[
              msup[mn[2]mn[2]]
              mo[−]mn[4]mo[[(<)]]mn[1]mo[[(>)]]mo[[(<)]]mn[5]mo[[(>)]]
              mo[=]mn[4]mo[−]mn[20]mo[=]mo[−]mn[16]
            ]
          ]
        ]
        mtr[
          mtd[mi[x]]
          mtd[mo[=]]
          mtd[
            mrow[
              mfrac[mrow[mo[−]mn[2]mo[±]msqrt[mrow[mo[−]mn[16]]]]mn[2]]
              mo[=]
              mfrac[mrow[mo[−]mn[2]mo[±]mn[4]mi[i]]mn[2]]
              mo[=]
              mo[−]mn[1]mo[±]mn[2]mi[i]
            ]
          ]
        ]
      ]
    ]
  ]

  section[
    h2[7. Numerically Stable Formula (Citardauq)]
    p[To avoid catastrophic cancellation when
      math{xmlns=[http://www.w3.org/1998/Math/MathML]}[
        mrow[msup[mi[b]mn[2]]mo[≫]mn[4]mo[|]mi[a]mi[c]mo[|]]
      ], compute the larger-magnitude root first and use Vieta's product for the second:
    ]
    math{xmlns=[http://www.w3.org/1998/Math/MathML] display=[block]}[
      mrow[
        mi[q]mo[=]mo[−]mfrac[mn[1]mn[2]]
        mrow[
          mo[[(<)]]
          mi[b]mo[+]
          mo[sgn]mo[[(<)]]mi[b]mo[[(>)]]
          msqrt[mrow[msup[mi[b]mn[2]]mo[−]mn[4]mi[a]mi[c]]]
          mo[[(>)]]
        ]
        mo[,]
        mspace{width=[1.2em]}[]
        msub[mi[x]mn[1]]mo[=]mfrac[mi[q]mi[a]]
        mo[,]
        mspace{width=[1.2em]}[]
        msub[mi[x]mn[2]]mo[=]mfrac[mi[c]mi[q]]
      ]
    ]
  ]
]
]
